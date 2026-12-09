# Stage 5, PR 2: What Installed Copies Need Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The desktop window and the page at `/app` get an About dialog with the version, the licences, the data notices and NOTICE's own words; and a copy installed from a package behaves as the desktop design says: the CLI finds the installed and portable homes, the first run offers to import an earlier folder, the bar cache sits in the OS's cache folder, alerts reach the OS's own notification centre on macOS and Windows, launch at login uses the bundle's login item on macOS, and the app says when a newer release is out.

**Architecture:** The About dialog is a kit dialog registered in stage 4's main-menu registry; the macOS menu's About row opens it. `internal/paths` gains the cache folder and an `Env.UserCacheDir`; `internal/cli` drops `FindPaths` for `paths.Resolve`. `internal/importhome` copies an earlier folder into an empty home, keys included through `internal/keys`, and the shell's first-run screen calls it. `internal/desktop/notify` gets a native macOS backend (Objective-C through cgo, `UNUserNotificationCenter`) and a Windows backend (WinRT toasts under the AUMID), each used only when it can work. Stage 3's login package adds `SMAppService`, the AppImage's own path and the translocation check. `internal/update` asks GitHub's latest-release API at most once a day.

**Tech Stack:** Go 1.27.1, cgo with Objective-C on macOS (as `macmenu` and `pinch` have), `golang.org/x/sys/windows`, a WinRT toast library chosen in R11 Step 1, `gioui.org/x/explorer` (stage 4), stage 4's `internal/keys`, `net/http/httptest`, Computer Use on TradingView Desktop (one look at its About window).

**Spec:** desktop design ("Data folder": where it is, first run of an installed copy; "UI building blocks": notifications, the macOS menu's About TradeCraft); data design ("Terms and attribution, in the app": FRED's notice in the about box; "Keys … where keys are stored": items per data folder); stage 1b overview decisions 3 and 4; stage 3 PR 2 (launch at login, `SMAppService` once bundled); stage 4 decision 9 (Windows toasts and the macOS bundle in stage 5); overview decisions 5, 8, 15, 16.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-5-2-installed`, cut from `main` once stage 4 has merged.
- **Never PowerShell, never a script host,** for toasts or anything else on Windows (the launcher's Defender incident of October 2026 came from a hidden PowerShell install route).
- **The import copies, never moves or merges.** The source folder is left untouched, its keychain items included.
- **NOTICE is quoted whole** wherever the About dialog shows it: "TradeCraft is an independent project. It is not affiliated with, endorsed by, or connected to TradingView, Inc. or Part-Time Quant. "TradingView" is a trademark of TradingView, Inc."
- **The update check sends nothing but the request:** `GET https://api.github.com/repos/srivathsanvenkateswaran/TradeCraft/releases/latest` with `User-Agent: TradeCraft/<version>` and `Accept: application/vnd.github+json`, through `httpx` (so the proxy setting applies); no id, no count, no cookie. It never blocks start and never shows an error.

## Review Focus

- **An installed copy beside a checkout on the same machine:** two homes, two locks, the start script's server on 3777 and the app's on 3778. Expected: each says its `Data:` folder; the first-run screen offers the import from the checkout the user picks. Task R10 `TestImportFromACheckout`.
- **A picked folder that isn't TradeCraft's,** or a `data/` folder itself, or a home with a `state.json` already. Expected: the first two are told apart (a `data` folder is accepted as its parent's), anything else is refused with a sentence; a home with data is never merged into. Task R10 `TestNotATradeCraftFolderIsRefused`, `TestADataFolderIsAccepted`, `TestNeverIntoAHomeWithState`.
- **Keys after an import:** keys of the earlier folder live in the keychain under its own folder id (stage 4: service `TradeCraft <data folder id>`, the id derived from the folder's path), so a file copy leaves them behind. Expected: each key is copied into the new home's store through `internal/keys`; a key that can't be read without a prompt the user declines is listed on the screen as "to enter again"; `data/secrets.json` (the file fallback) is written by the new store at 0600, never copied as a file. Task R10 `TestKeysComeAlong`, `TestAKeyThatCantBeReadIsListed`, `TestSecretsFileStaysOwnerOnly`.
- **Launch at login from a path that won't exist next time:** an AppImage (its binary is inside a FUSE mount), a Mac app run from Downloads (translocated to a random read-only path), or a Mac that already has stage 3's LaunchAgent. Expected: the AppImage's own file (`$APPIMAGE`) is what starts; a translocated app refuses with "Move TradeCraft to Applications first"; `SMAppService` replaces the LaunchAgent, never both. Task R11 `TestAppImageStartsItself`, `TestTranslocatedAppRefuses`, `TestSMAppServiceRemovesTheLaunchAgent`, `TestRegisterFailureFallsBackToTheLaunchAgent`.
- **Notifications from an ad-hoc signed app** that macOS won't authorise. Expected: the `osascript` fallback, once decided per run. Task R11 `TestRefusedAuthorisationFallsBack`.
- **GitHub unreachable, rate-limited (403 with `x-ratelimit-remaining: 0`), or answering a pre-release or an older version.** Expected: nothing shown, next try tomorrow; only a strictly newer stable version is announced, once. Task R12 `TestRateLimitIsSilent`, `TestOnlyANewerStableVersion`, `TestAnnouncedOnce`.

---

### Task R7: The About dialog

**Files:**
- Create: `internal/desktop/shell/about.go`, `about_test.go`, golden cases in `internal/desktop/shell/golden_about_test.go`
- Modify: the main menu's registry (stage 4's `addMenuRow(MenuMain, …)`), `internal/desktop/macmenu` (About TradeCraft opens it), `docs/superpowers/specs/tradingview-ui-measurements.md` (a row for TradingView Desktop's About window)

**Interfaces:**
- Consumes: `version.Short()`, `notices.Text()` (PR 1), the kit's dialog, stage 4's FRED notice text (its PR 12's constant), the shell's `Config.OpenURL`.
- Produces: `func (s *Shell) openAbout()`.

The dialog, top to bottom: the logo (64 dp) and "TradeCraft"; "Version 0.1.0 (a1b2c3d4e5f6)"; "Free and open source, under the MIT or Apache 2.0 licence."; buttons "Open-source licences" (a scrolling dialog of `notices.Text()`) and "Source code" (opens the repository); the data notices (FRED's sentence verbatim from the data design; "Data from CoinGecko" with its link; "Market data comes from each provider under its own terms. Nothing in TradeCraft is financial advice."); and NOTICE's sentences, quoted whole as the Global Constraints give them. Sizes and position follow TradingView Desktop's About window as measured in Step 1; if it has none worth matching, the kit's standard dialog at 400 dp wide.

- [ ] **Step 1: Measure** TradingView Desktop's About window (Computer Use, that app only): size, placement, what it lists, the button labels' style. Write the row in the measurements file. No wording is copied.
- [ ] **Step 2: Write the failing tests:** `TestAboutShowsTheVersion`; `TestAboutLinksTheLicences` (the button opens the notices, scrolled to the top, closed by Esc); `TestAboutHasTheDataNotices` (FRED's sentence verbatim, CoinGecko's link); `TestAboutQuotesNoticeWhole` (NOTICE's two sentences, byte for byte as in the file); `TestTheMacMenuOpensAbout`; `TestAboutInThePage` (the main menu's row on the web surface); goldens of the dialog in both themes at 1× and 2×.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ ./internal/desktop/macmenu/ -run 'About|MacMenuOpensAbout'`. Expected: FAIL.
- [ ] **Step 4: Implement,** and draw the goldens with `golden-update`; look at them.
- [ ] **Step 5: Run** the packages and the `golden` job. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "About TradeCraft: version, licences, data notices, on both surfaces"`

---

### Task R9: The CLI on `internal/paths`, and the cache folder

**Files:**
- Modify: `internal/paths/paths.go` (`Home.CacheDir`, `Env.UserCacheDir`, `OS()`), `paths_test.go`, `internal/cli/backend.go` (`FindPaths` replaced by `paths.Resolve`; `--root` stays the root flag), the CLI's tests that expected "no checkout, no writes", `internal/barstore` (its root is `Home.CacheDir/bars`; a store found under `DataDir/cache/bars` in an installed home is moved once at start, under the lock), `docs/cli.md`

**Interfaces:**
- Produces: `Home.CacheDir string`; `Env.UserCacheDir func() (string, error)`.

- [ ] **Step 1: Write the failing tests:** `TestInstalledCacheIsTheOSCacheFolder` (`Installed`: `<UserCacheDir>/TradeCraft`); `TestOtherHomesKeepDataCache` (`Root`, `Portable`, `Checkout`: `DataDir/cache`); `TestQTDataDirKeepsItsCache` (`DataDirFromEnv`: `DataDir/cache`); `TestTheCLIFindsTheInstalledHome` (no checkout, no root: the installed home, writes allowed under the lock); `TestTheCLIFindsAPortableHome` (`portable.txt` beside the CLI's executable); `TestAnOldCacheMovesOnce` (bars under `data/cache/bars` in an installed home are moved to the cache folder and the old folder removed; a second start does nothing).
- [ ] **Step 2: Run** `go test ./internal/paths/ ./internal/cli/ ./internal/barstore/ -run 'Cache|FindsThe|FindsAPortable|OldCacheMoves'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/paths/... ./internal/cli/... ./internal/barstore/... ./internal/server/...` and the same on the `windows` job. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Paths: the CLI finds installed and portable homes; installed copies cache in the OS's cache folder"`

---

### Task R10: The first-run import

**Files:**
- Create: `internal/importhome/importhome.go`, `importhome_test.go`, `internal/desktop/shell/firstrun.go`, `firstrun_test.go`, golden cases for the screen
- Modify: the Settings dialog's section from stage 3's PR 2 (an "Import from an earlier TradeCraft folder…" row), `cmd/tradecraft-desktop/run.go` (decides whether to show the screen)

**Interfaces:**
- Consumes: `paths.Home`, stage 4's `Config.Files` (the folder picker through `gioui.org/x/explorer`).
- Produces:

```go
package importhome
// Source finds the home inside a picked folder: the folder itself when it holds data/state.json, its
// parent when it is a data folder holding state.json; else ErrNotTradeCraft.
func Source(picked string) (root string, err error)
// Import copies data/*.json and custom/*.js from root into to, but not data/cache, the lock,
// tradecraft-app.json, pairing.json (browsers pair again with the new folder, whose cookie name
// differs) or secrets.json; copies each stored key from root's key store into to's through keys
// (to's store writes secrets.json itself, at 0600, when it has no OS store); writes
// data/imported-from.txt ("<root>\n<RFC 3339 time>\n"); and refuses with ErrHasState when to
// already has data/state.json.
func Import(root string, to paths.Home, now time.Time, open func(paths.Home) (*keys.Keys, error)) (Report, error)
type Report struct{ From string; Files []string; Keys []string; KeysToEnter []string }
var ErrNotTradeCraft, ErrHasState error
```

The screen shows only when `Home.Kind == Installed` and `data/state.json` doesn't exist: the logo, "Welcome to TradeCraft", and two buttons, "Import from an earlier TradeCraft folder…" and "Start fresh". After an import the app loads the copied state as if it had started with it. The Settings row, when the home has a `state.json`, first moves the current `data` folder to `data.before-import-<YYYY-MM-DD>` (said in its confirmation), then imports into the empty folder; it never merges.

- [ ] **Step 1: Write the failing tests:** `TestImportFromACheckout`; `TestADataFolderIsAccepted`; `TestNotATradeCraftFolderIsRefused`; `TestNeverIntoAHomeWithState`; `TestTheSourceIsUntouched` (hashes before and after); `TestCacheAndLockAreNotCopied`; `TestFirstRunShowsOnlyForAnEmptyInstalledHome`; `TestStartFreshWritesNothing` (the screen goes; `state.json` is written by the first change, as before); `TestTheSettingsRowMovesTheOldDataAside`; `TestKeysComeAlong` (go-keyring's mock: a key under the old folder's service is under the new folder's after the import, and still under the old one); `TestAKeyThatCantBeReadIsListed` (the old store's `Get` fails: `KeysToEnter` names it and the screen lists it); `TestSecretsFileStaysOwnerOnly` (a file-fallback source: the new `secrets.json` is 0600 on Unix); `TestPairingIsNotCopied`; goldens of the screen (with and without keys to enter) in both themes.
- [ ] **Step 2: Run** `go test ./internal/importhome/ ./internal/desktop/shell/ -run 'Import|ADataFolder|NotATradeCraft|NeverInto|SourceIsUntouched|CacheAndLock|FirstRun|StartFresh|SettingsRowMoves|KeysCome|KeyThatCant|SecretsFile|PairingIsNot'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the packages and the `golden` job. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "First run of an installed copy: import an earlier folder, or start fresh"`

---

### Task R11: Native notifications and launch at login

**Files:**
- Create: `internal/desktop/notify/native_darwin.go`, `native_darwin.m`, `native_windows.go`, `native_test.go`, `internal/desktop/login/smapp_darwin.go`, `smapp_darwin.m`
- Modify: `internal/desktop/notify/notify.go` (`New` picks the backend), stage 3's login package (macOS: `SMAppService.mainApp` when bundled on macOS 13+, removing an earlier LaunchAgent plist once it registers, and falling back to the LaunchAgent when `register()` fails, as it may for an ad-hoc build; refusing with a sentence when the executable's path is under `AppTranslocation`; Linux: the autostart file's `Exec` is `$APPIMAGE` when that is set, else the executable), `cmd/tradecraft-desktop/run.go` (Windows: `SetCurrentProcessExplicitAppUserModelID(<bundle id>)` before the first window), `go.mod` if Step 1 picks a library

**Interfaces:**
- Consumes: stage 4's `notify.Desktop`, `Notification`; `gioui.org/app.ID` (the bundle id, set by the release build; `""` in development).
- Produces: `func (d *Desktop) Native() bool` (true when the OS's own centre is in use, for the Settings row that says how alerts are shown).

macOS: native only when `NSBundle.mainBundle.bundleIdentifier` is set (a `.app`), asking for authorisation at the first notification, not at launch; refused or failed, `osascript` for the rest of the run. Windows: a toast only when a Start-menu shortcut with the AUMID exists, in the user's Start menu (`%AppData%\Microsoft\Windows\Start Menu\Programs\TradeCraft.lnk`, which the MSI creates) or the all-users one (`%ProgramData%\Microsoft\Windows\Start Menu\Programs\TradeCraft.lnk`, should the MSI ever install for everyone), else stage 4's sound-and-toast. Linux: unchanged.

- [ ] **Step 1: Choose the Windows toast call:** read `git.sr.ht/~jackmordaunt/go-toast/v2`'s Windows source. Use it if it calls WinRT through COM with no PowerShell or other process; else write the WinRT `ToastNotificationManager` calls with `golang.org/x/sys/windows` in `native_windows.go`. Record the choice and why in the commit.
- [ ] **Step 2: Write the failing tests:** `TestNativeOnlyInABundle` (darwin, with the bundle check injected); `TestRefusedAuthorisationFallsBack`; `TestToastsNeedTheShortcut` (windows, with the shortcut check injected); `TestNoProcessIsStarted` (windows: the toast path starts no child process; checked through an injected `exec` that fails the test); `TestToastsFindTheAllUsersShortcut`; `TestLoginUsesSMAppServiceInABundle` (darwin, injected); `TestLoginKeepsTheLaunchAgentOutsideABundle`; `TestSMAppServiceRemovesTheLaunchAgent`; `TestRegisterFailureFallsBackToTheLaunchAgent`; `TestTranslocatedAppRefuses`; `TestAppImageStartsItself` (linux: with `APPIMAGE=/home/u/Apps/tradecraft.AppImage`, the autostart file's `Exec` is that path).
- [ ] **Step 3: Run** `go test ./internal/desktop/notify/ ./internal/desktop/login/` on the Mac and in the `windows` job. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the packages on both. Expected: PASS. Then by hand on the reference Mac, after PR 5's bundle exists or with a hand-made `.app` around a dev build: an alert's notification comes from "TradeCraft" with the app's icon; turning launch at login on shows TradeCraft under System Settings › General › Login Items.
- [ ] **Step 6: Commit** `git commit -m "Notifications from the OS's own centre; launch at login from a bundle, an AppImage, never a translocated path"`

---

### Task R12: The update notice

**Files:**
- Create: `internal/update/update.go`, `update_test.go`, `internal/update/testdata/latest.json`, `internal/desktop/shell/updatenotice.go`, `updatenotice_test.go`
- Modify: the Settings section from stage 3's PR 2 (a "Check for updates" switch, on by default), `cmd/tradecraft-desktop/run.go` (starts the checker after the first frame), `internal/state` or `data/desktop.json` (the desktop's own file: `updates: {checked, announced, off}`)

**Interfaces:**
- Produces: as the overview's "Names used across files". `Check` returns the latest stable release and whether it is newer than `Current` by semantic version (pre-release versions of the current one count as older); it asks at most once per `Every` (24 h) across restarts, through `State`.

The notice is the kit's toast, shown once per version: "TradeCraft 0.2.0 is available." with a "Download" button that opens `https://srivathsanvenkateswaran.github.io/TradeCraft/` and a close button. A `0.1.0-dev` build never checks. `TC_NO_UPDATE_CHECK=1` turns it off for packagers.

- [ ] **Step 1: Write the failing tests** against `httptest`: `TestOnlyANewerStableVersion` (0.1.0 → 0.2.0 yes, 0.1.0 → 0.1.0 no, 0.2.0 → 0.1.0 no, 0.1.0-rc.2 → 0.1.0 yes); `TestOncePerDay` (two `Check`s within 24 h: one request, across a restart through the state); `TestRateLimitIsSilent` (403 and a 5xx: no error shown, the next try after 24 h); `TestAnnouncedOnce`; `TestOffMeansNoRequest` (the switch, `TC_NO_UPDATE_CHECK=1`, a dev build); `TestTheRequestCarriesNothingElse` (method, path, `User-Agent`, `Accept`; no cookie, no query); `TestTheNoticeOpensTheSite`.
- [ ] **Step 2: Run** `go test ./internal/update/ ./internal/desktop/shell/ -run 'Newer|OncePerDay|RateLimit|AnnouncedOnce|OffMeans|CarriesNothing|NoticeOpens'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the packages. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Update notice: a toast when a newer release is out, checked at most once a day"`

---

### Task R13: The README

**Files:**
- Modify: `README.md` (the data folder paragraph under "Run it", "Command line and AI agents", the notifications and launch-at-login lines, the keys' part, the About dialog), `docs/superpowers/specs/2026-12-09-data-sources-design.md` (the Risks row "Keys readable by any program of the same user": its mitigation "Security.framework once binaries are signed" becomes "reconsidered at stage 5 and kept on go-keyring, since the CLI, the server and start-script builds read the same keys (stage 5 overview, decision 9)")

- [ ] **Step 1: Write** the About dialog's place in the menu; that an import brings keys along (or lists those to enter again) and that browsers pair again; launch at login for an AppImage and for a Mac app that must be in Applications first; the table of homes and cache folders per OS (the overview's "Data folder per OS"); that the CLI now finds installed and portable homes; the first-run import and the Settings row; how alerts reach the OS per system and per kind of install (portable: in-app only); the update notice, how to turn it off, and that TradeCraft doesn't update itself; that keys stay in the login keychain through `/usr/bin/security` even in the signed app, and why (overview decision 9).
- [ ] **Step 2: Check** each path on the reference Mac with an installed-rule home (`-home` unset, run from outside a checkout).
- [ ] **Step 3: Commit** `git commit -m "README: installed copies, the first run, notifications and updates; the data design's keys row"`

## Self-review notes

- **Checked in the code:** `paths.Kind` has `Root`, `Portable`, `Checkout`, `Installed`; `Home` has `DataDir`, `CustomDir`, `DataDirFromEnv`; `cli.FindPaths` accepts only a checkout as root (`backend.go:117`).
- Stage 4's names used here (`notify.Desktop`, `Config.Files`, `internal/barstore`, the Settings registry) are re-read in each task's first step, since stage 4 may have changed them while it was built.
