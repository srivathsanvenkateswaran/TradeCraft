# Stage 5, PR 6: The Windows MSI and Portable Zip Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The release workflow builds `tradecraft.exe` for x64 and arm64 with an icon, version resource and manifest, packs it as a portable zip and as a per-user MSI with a Start-menu shortcut carrying the AppUserModelID, tests install, upgrade and uninstall on Windows runners, and signs the exe and MSI when the owner has chosen and configured a signing service.

**Architecture:** `go-winres` (a `tool` line in `go.mod`, never linked) writes the `.syso` resources from `cmd/tradecraft-desktop/winres/winres.json` and the icons of R20 at build time. `build/release/windows/` holds the WiX 5 source, `package.ps1` (zip and MSI), `install-test.ps1` and `sign.ps1`. A `windows` job in `release.yml` builds both architectures on `windows-latest`; an `msi-test` job installs the x64 MSI there and the arm64 MSI on `windows-11-arm`.

**Tech Stack:** Go 1.27.1 (no cgo on Windows), `github.com/tc-hib/go-winres` (build tool), WiX Toolset 5 as a pinned `dotnet tool`, `msiexec`, `signtool` from the runner's Windows SDK, GitHub's `windows-latest` and `windows-11-arm` runners.

**Spec:** desktop design ("Packaging": per-user MSI with WiX, no UAC, the Start-menu shortcut's AppUserModelID, the portable zip with `portable.txt`; the launcher matches its own MSI publisher against the uninstall entry); the launcher's `PackageKind`: "Windows zip with the exe at the top level"; overview decisions 13 and 14, owner's list 2.

> **Refreshed 2026-12-15** against `main` at `eb48466e`. What changed:
>
> - An upgrade now meets an app with several windows, any of which can refuse to close while a layout has unsaved changes. R25 says what the session's end does instead, and its install test has that case.
> - Nothing in the code answers `WM_QUERYENDSESSION` or `WM_ENDSESSION` yet.
> - The `windows` job of `desktop.yml` builds the app and tests `single`, but doesn't run `cmd/tradecraft-desktop`'s tests; R24's console test has to be added to it.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-5-6-windows`, cut from `main` once PR 5 has merged.
- **Per-user only:** the MSI never asks for elevation and writes nothing outside the user's profile and `HKCU`.
- **The exe is at the zip's top level,** beside `portable.txt` and the licence files, with no folder around them.
- **The `UpgradeCode` is written once** in `tradecraft.wxs` and never changed; a test pins it.
- **Signing is optional and pluggable:** repository variable `WINDOWS_SIGNING` = `none` (default) or the backend the owner chose; only that backend's secrets are read, only in the `release` environment.

## Review Focus

- **An upgrade while TradeCraft runs, and an uninstall** (overview Review Focus 1). Task R25 `install-test.ps1`.
- **A release candidate followed by the final release with the same MSI version** (`0.1.0-rc.1` and `0.1.0` are both 0.1.0 to Windows Installer). Expected: the final installs over the candidate as an upgrade. Task R25 `install-test.ps1` (rc then final).
- **`tradecraft.exe -version` in a terminal** from a GUI-subsystem exe. Expected: it prints in the terminal it was started from. Task R24 `TestArgumentsAttachTheParentConsole`.

---

### Task R24: The exe's resources and the portable zip

**Files:**
- Create: `cmd/tradecraft-desktop/winres/winres.json`, `cmd/tradecraft-desktop/console_windows.go`, `console_windows_test.go`, `build/release/windows/portable.txt`, `build/release/windows/package.ps1` (the zip part)
- Modify: `go.mod` (`tool github.com/tc-hib/go-winres`), `.gitignore` (`cmd/tradecraft-desktop/*.syso`), `.github/workflows/release.yml` (a `windows` job, matrix `amd64`, `arm64`, needs `page`)

`winres.json`: the icon from `build/release/icons/tradecraft.ico`; version info (`ProductName` TradeCraft, `CompanyName` TradeCraft contributors, `FileDescription` TradeCraft, `LegalCopyright` "© 2026 TradeCraft contributors", `OriginalFilename` tradecraft.exe); a manifest with `PerMonitorV2` DPI awareness, `longPathAware`, Windows 10 and 11 `supportedOS`, `asInvoker`. The job runs `go tool go-winres make --product-version <v> --file-version <numeric v>` in `cmd/tradecraft-desktop`, then `go build` with `-ldflags "-H windowsgui …"` and `-X gioui.org/app.ID=<bundle id>`, then `package.ps1 -Zip`. `console_windows.go`: when the process has arguments, `AttachConsole(ATTACH_PARENT_PROCESS)` and point `os.Stdout` and `os.Stderr` at it, so `-version` and flag errors print in a terminal.

- [ ] **Step 1: Write the failing tests:** `TestArgumentsAttachTheParentConsole` (windows; the attach called through an injected function only when `len(os.Args) > 1`); in `build/release`, `TestThePortableZipHasTheExeAtTheTop` (opens a zip made by `package.ps1` in the job's dry run, or a fixture zip in the same layout, and checks entries `tradecraft.exe`, `portable.txt`, `LICENSE-MIT`, `LICENSE-APACHE`, `NOTICE`, `THIRD_PARTY_NOTICES.txt` at the top level).
- [ ] **Step 2: Run** them in the `windows` job of `desktop.yml` and `go test ./build/release/`. Expected: FAIL.
- [ ] **Step 3: Implement** the resources, console attach, zip and job.
- [ ] **Step 4: Run** the dry run. Expected: both zips; in the job, `tradecraft.exe -version` prints the version; `(Get-Item tradecraft.exe).VersionInfo` shows the product name and version; the zips pass `check`.
- [ ] **Step 5: Commit** `git commit -m "Windows: icon, version resource and manifest; the portable zip for x64 and arm64"`

---

### Task R25: The MSI, its install tests, and the signing hook

**Files:**
- Create: `build/release/windows/tradecraft.wxs`, `install-test.ps1`, `sign.ps1`, `build/release/windows_test.go` (reads the `.wxs`)
- Modify: `build/release/windows/package.ps1` (`-Msi`), `.github/workflows/release.yml` (MSI build in the `windows` job; an `msi-test` job, matrix `windows-latest` x64 and `windows-11-arm` arm64; the signing steps), `build/release/info.go`'s caller (`-windows-signing`)

`tradecraft.wxs` (WiX 5): `Package Name="TradeCraft" Manufacturer="TradeCraft contributors" Scope="perUser" Version="<x.y.z>" UpgradeCode="<a GUID generated once>" Compressed="yes"`; `MajorUpgrade AllowSameVersionUpgrades="yes" DowngradeErrorMessage="A newer TradeCraft is already installed."`; files in a directory with the id `INSTALLFOLDER` under `[LocalAppDataFolder]Programs\TradeCraft` (the launcher passes `INSTALLFOLDER` on its command line and finds the exe through the uninstall entry's `InstallLocation`, so `ARPINSTALLLOCATION` is set to it); every component has an `HKCU\Software\TradeCraft` registry value as its KeyPath and each created folder a `RemoveFolder`, which per-user packages need to pass ICE38, ICE64 and ICE91; `util:CloseApplication` for `tradecraft.exe`, so an upgrade under `/qn` or `/passive` asks a running TradeCraft to close; a Start-menu shortcut `TradeCraft` with `ShortcutProperty Key="System.AppUserModel.ID" Value="<bundle id>"`; `ARPPRODUCTICON` from the `.ico`; `ARPURLINFOABOUT` the landing page; no UI extension (msiexec's basic progress dialog; the launcher runs it `/passive`). Nothing under the data folder.

Before relying on `CloseApplication`, check that Gio's Windows window answers `WM_QUERYENDSESSION` and `WM_CLOSE` and that the app saves its state on `WM_ENDSESSION`; nothing in the repository handles them today, so add what is missing to `cmd/tradecraft-desktop` in this task with a test. The app may have several windows, and one whose tabs have unsaved layout changes (autosave off) refuses a close and asks first (`deskWindow.onClosing`, `closequestion.go`). A silent upgrade would hang on that question, so the session's end goes to `desktop.askToQuit`, which asks nothing: the changes are kept as drafts and show again at the next launch.

`install-test.ps1 -Msi <first> -Msi2 <second>` (two builds of the same commit stamped `0.1.0-rc.1` and `0.1.0`): `msiexec /i <first> /qn /l*v log.txt` with no elevation; `%LocalAppData%\Programs\TradeCraft\tradecraft.exe -version` prints the first version; the shortcut exists and its AUMID property is the bundle id; the uninstall entry under `HKCU` names Manufacturer "TradeCraft contributors"; write `%AppData%\TradeCraft\data\marker.txt`; start `tradecraft.exe -home <temp>` on a home whose `desktop.json` has two windows and whose open layout has an unsaved draft, and leave it running; install the second `/qn`: Restart Manager closes the running copy (or the log records the file-in-use reboot, which fails the test); the exe now prints the second version; the marker is there; `msiexec /x /qn`: the program folder and shortcut are gone, the marker is still there.

`sign.ps1 -Backend <name> <files>`: `none` returns at once; the backend the owner chose (SignPath Foundation through `signpath/github-action-submit-signing-request`, or Azure Artifact Signing through Microsoft's signing action with OIDC, or a `.pfx` with `signtool sign /fd sha256 /tr <timestamp url> /td sha256`) signs the exe before it is zipped or packed, and the MSI after; `signtool verify /pa /v` follows any signing. Only `none` and the chosen backend are written; until the owner chooses, only `none`, and the PR says so.

- [ ] **Step 1: Write the failing tests:** `TestTheInstallFolderIdIsINSTALLFOLDER`; `TestARPInstallLocationIsSet`; `TestEveryComponentHasAnHKCUKeyPath`; `TestTheUpgradeCodeNeverChanges` (the GUID in the `.wxs` equals the constant in the test); `TestTheMSIIsPerUser` (`Scope="perUser"`, no `InstallPrivileges="elevated"`); `TestTheShortcutCarriesTheAUMID`; `TestNothingUnderTheDataFolder` (no component targets `AppDataFolder`); and `install-test.ps1` in the `msi-test` job against a missing MSI.
- [ ] **Step 2: Run** `go test ./build/release/ -run 'UpgradeCode|PerUser|ShortcutCarries|NothingUnder'` and the dry run. Expected: FAIL.
- [ ] **Step 3: Implement** the `.wxs`, `package.ps1 -Msi`, `install-test.ps1`, `sign.ps1` with `none`, and the jobs.
- [ ] **Step 4: Run** the dry run. Expected: both MSIs built with no ICE error from `wix build`; `install-test.ps1` passes on x64 and arm64; `check -families macos,windows,server,cli` passes; `build-info.json` says `WindowsSigning: none`.
- [ ] **Step 5: Check by hand** on the owner's Windows 11 PC: download the dry run's MSI with Edge; SmartScreen's warning and its "More info" › "Run anyway" path, wording as seen; install; an alert's toast comes from TradeCraft with its icon; Start-menu search finds it; Settings › Apps lists it under the user. Note each in the PR for the README.
- [ ] **Step 6: When the owner has chosen a signing service:** add its backend to `sign.ps1`, push a test tag and stop at "waiting for review" (**the owner approves the `release` environment; an agent never does**), then check that `signtool verify` passes, and the download shows the signer's name in SmartScreen's dialog. Delete the test release afterwards.
- [ ] **Step 7: Commit** `git commit -m "Windows: the per-user MSI with the AUMID shortcut, install tests on x64 and arm64, a signing hook"`

---

### Task R26: The README

**Files:**
- Modify: `README.md` (the download section's Windows rows; "Install on Windows")

- [ ] **Step 1: Write** the MSI (per user, no administrator; where it installs; Start menu), the portable zip (unzip anywhere, data beside the exe, no OS notifications), SmartScreen's warning and the path through it with the wording from R25 Step 5 when unsigned, or the signer's name when signed (from `build-info.json`), how to uninstall (Settings › Apps; the data folder stays, with its path), and arm64.
- [ ] **Step 2: Check** against the dry run's files.
- [ ] **Step 3: Commit** `git commit -m "README: installing on Windows"`

## Self-review notes

- WiX 5's `Scope="perUser"` maps `ProgramFiles6432Folder` to `%LocalAppData%\Programs`; the `.wxs` names `LocalAppDataFolder\Programs` directly so the target can't move with a WiX default.
- The launcher's ADR 0003 moves Windows installs to WinGet with the MSI as fallback; a WinGet manifest is out of stage 5 (overview "In and out"). Its `winget-spec.md` asks WinGet packages for `Scope="perUserOrMachine"`; that change belongs to the WinGet follow-up. The launcher passes no scope on a fresh install today, so `perUser` works with it now.
- The launcher's README says new Windows installs go to `Program Files\ArtCraft\<App>` for everyone; its code (`install.rs`, `detect.rs`) does otherwise, and this plan follows the code.
