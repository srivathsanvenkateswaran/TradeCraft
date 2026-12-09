# Stage 3, PR 2: The Desktop's Own Settings (System Theme, Launch at Login, Proxy) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The desktop app follows the system's light or dark appearance when asked, can start at login, and sends its data requests through a proxy, as TradingView Desktop does.

**Architecture:** Small desktop-only packages that the shell never imports: `internal/desktop/appearance` reads and watches the system's appearance (a cgo hook on macOS, the registry on Windows, the desktop portal over D-Bus on Linux); `internal/desktop/autostart` turns launch at login on and off (a LaunchAgent, the `Run` key, an autostart file); the proxy is a `func(*http.Request) (*url.URL, error)` that `internal/httpx`'s one transport reads through an atomic, and both WebSocket dials use that client. The shell gets what the desktop needs and the page leaves unused: a theme it shows without writing it (`ShowTheme`), a `Prefs.Desktop` part of `desktop.json`, and `Config.Desktop` with the main menu's rows (L8).

**Tech Stack:** Go 1.27.1, cgo on macOS (as `macmenu` and `pinch`), `golang.org/x/sys/windows/registry`, `github.com/godbus/dbus/v5` (already in `go.mod`, from Gio).

**Spec:** parity design, "Parity, item by item" (the row "Following the system's light or dark theme, launch at login, proxy setting", desktop, stage 3) and "What differs per surface"; overview decisions 17 and 18; measurements section 22 (Color theme ▸ System, Dark, Light), section 2.4 (the main menu's rows), and [D] (LM3).

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-3-2-desktop-settings`, cut from `main` once stage 1c has merged and stage 2's PR 2 has (it adds `Prefs.Draw` beside which `Prefs.Desktop` goes).
- The shell's part is `Shell.ShowTheme`, `Prefs.Desktop`, `Config.Desktop` (`DesktopHooks`), `desktopsettings.go` and the main menu's rows, all unused in the page, which has no `Config.Desktop`. `internal/desktop/appearance`, `autostart` and the proxy code are never imported by the shell or the page; the `wasm` job and `build/wasm-imports.sh` stay green.
- `settings.theme` is never written by following the system (decision 17).
- Turning launch at login on writes outside the data folder (a LaunchAgent, a registry key, an autostart file); it is the one thing the app writes there, only when the user switches it on, and switching it off removes exactly what was written.
- Tests never touch the real user's LaunchAgents, registry or autostart folder: every path and key comes through a test hook pointed at `t.TempDir()` or a fake registry.

## Review Focus

- **The system's appearance changes while a dialog or menu is open,** or during a drag. Expected: the theme switches in the next frame, what is open stays open (as `applyTheme` keeps the host), and nothing is written to the state. Task L5 `TestASystemChangeKeepsWhatIsOpen`.
- **A proxy that doesn't answer or a URL that isn't one.** Expected: the field refuses what isn't `http`, `https` or `socks5` with a host; a dead proxy makes loads fail with the provider's usual message naming the proxy, and clearing the field brings the direct connection back without a restart. Task L7 `TestAProxyThatRefusesSaysSo`, `TestClearingTheProxyGoesDirect`.
- **Launch at login from a copy that moved.** The app was switched on from one folder, then moved. Expected: the switch reads as on only when what is registered names this executable; switching on again rewrites it. Task L6 `TestAnEntryForAnotherCopyIsOff`.

---

### Task L5: Following the system's appearance

**Files:**
- Create: `internal/desktop/appearance/appearance.go`, `appearance_darwin.go` (cgo), `appearance_windows.go`, `appearance_linux.go`, `appearance_other.go`, `appearance_test.go`, `appearance_darwin_test.go`
- Create: `internal/desktop/shell/showtheme.go`, `showtheme_test.go`
- Modify: `internal/desktop/shell/view.go` (`sync` takes the shown theme over `v.Theme`), `internal/desktop/shell/prefs.go` (`Prefs.Desktop`), `cmd/tradecraft-desktop/run.go` (watches while the pref is on)

**Interfaces:**
- Produces:

```go
// package appearance
// Dark is whether the system's appearance is dark; ok is false where it can't be read (an old Linux without
// the portal), and the app then keeps the state's theme.
func Dark() (dark, ok bool)
// Watch calls fn on a goroutine of its own whenever the appearance changes, until stop. fn is never called
// twice with the same value in a row.
func Watch(fn func(dark bool)) (stop func())

// package shell
// ShowTheme shows the theme called name ("dark" or "light") without writing it, until ShowTheme(""), which
// goes back to the state's settings.theme. It may be called on any goroutine; it asks for a frame.
func (s *Shell) ShowTheme(name string)

// DesktopPrefs is the part of desktop.json that only the desktop app reads: "desktop".
type DesktopPrefs struct {
	Theme string // "system" to follow the system, "" for the state's theme: "theme"
	Proxy string // the proxy's URL, "" for none: "proxy"
	Extra map[string]json.RawMessage
}
func (s *Shell) DesktopPrefs() DesktopPrefs
func (s *Shell) SetDesktopPrefs(fn func(p *DesktopPrefs)) // written as the other prefs are
```

macOS: `NSApp.effectiveAppearance` best match against `NSAppearanceNameDarkAqua`, watched through the distributed notification `AppleInterfaceThemeChangedNotification` on the main thread. Windows: `HKCU\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, `AppsUseLightTheme` (0 is dark), watched with `RegNotifyChangeKeyValue`. Linux: `org.freedesktop.portal.Settings.Read("org.freedesktop.appearance", "color-scheme")` (1 is dark) and its `SettingChanged` signal.

- [ ] **Step 1: Write the failing tests:** `appearance`: `TestWatchCallsOncePerChange` (through the test hook that stands in for the system: dark, dark, light gives two calls), `TestStopEndsTheWatch`; on macOS `TestDarwinReadsTheAppearance` (sets `NSApp.appearance` to DarkAqua and Aqua in the test process); `shell`: `TestShowThemeDoesntWrite` (the fake state counts no `Update`; the kit's theme is the shown one), `TestShowThemeEmptyGoesBack`, `TestASystemChangeKeepsWhatIsOpen` (a menu open, `ShowTheme("light")`, a frame: the menu is open in the light theme), `TestDesktopPrefsRoundTrip` (both fields and an unknown key under `desktop` kept).
- [ ] **Step 2: Run** `go test ./internal/desktop/appearance/ ./internal/desktop/shell/ -run 'Watch|Stop|Darwin|ShowTheme|SystemChange|DesktopPrefs'`. Expected: FAIL.
- [ ] **Step 3: Implement.** `run.go` starts `Watch` when `DesktopPrefs().Theme` is `"system"` and calls `ShowTheme` with each value, and stops it when the pref goes.
- [ ] **Step 4: Run** `go test ./internal/desktop/... ./cmd/tradecraft-desktop/...`, `GOOS=windows go vet ./internal/desktop/appearance/`, `GOOS=linux go vet ./internal/desktop/appearance/` and `GOOS=js GOARCH=wasm go build ./internal/desktop/shell/`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Desktop: follow the system's light or dark appearance, without writing the theme"`

---

### Task L6: Launch at login

**Files:**
- Create: `internal/desktop/autostart/autostart.go`, `autostart_darwin.go`, `autostart_windows.go`, `autostart_linux.go`, `autostart_other.go`, `autostart_test.go`

**Interfaces:**
- Produces:

```go
// Enabled is whether this executable, exe, starts at login.
func Enabled(exe string) (bool, error)
// Set registers exe to start at login, or removes what Set registered.
func Set(on bool, exe string) error
```

macOS: `~/Library/LaunchAgents/io.github.srivathsanvenkateswaran.tradecraft.plist` with `ProgramArguments` [exe], `RunAtLoad` true, `ProcessType` Interactive; a bundled app later may use `SMAppService.mainApp` instead (stage 5). Windows: `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, value `TradeCraft` = `"exe"`. Linux: `$XDG_CONFIG_HOME/autostart/tradecraft.desktop` (`~/.config/autostart` when unset) with `Exec="exe"` and `X-GNOME-Autostart-enabled=true`. The identifier stays (P) until the design's decision 4 (packaging ids) is taken. On macOS 13 and later the system shows a "background item added" notice the first time the LaunchAgent is written; the README says so, and the switch's row says nothing of its own about it.

- [ ] **Step 1: Write the failing tests,** each OS's writer through its test hook (a home under `t.TempDir()`, a fake registry): `TestSetWritesTheEntry` (the plist's, the key's or the file's content, byte for byte against a fixture); `TestSetOffRemovesOnlyOurs` (another app's entry beside it stays); `TestEnabledReadsIt`; `TestAnEntryForAnotherCopyIsOff`; `TestAPathWithSpacesIsQuoted`.
- [ ] **Step 2: Run** `go test ./internal/desktop/autostart/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/autostart/`, then the same under `GOOS=windows` and `GOOS=linux` with `go vet`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Desktop: start at login on macOS, Windows and Linux"`

---

### Task L7: A proxy for data requests

**Files:**
- Create: `cmd/tradecraft-desktop/proxy.go`, `proxy_test.go`
- Modify: `internal/httpx/httpx.go` (`Client`'s transport reads its proxy through `SetProxy`'s atomic; a live `Transport` isn't swapped), `internal/desktop/live/dial.go` and `internal/providers/deriv.go` (both `websocket.Dial` calls pass `&websocket.DialOptions{HTTPClient: httpx.Client}` where they pass nil today), `cmd/tradecraft-desktop/run.go`

**Interfaces:**
- Produces:

```go
// package httpx
// SetProxy sets how every request and socket of the process finds its proxy; nil is the environment's
// (http.ProxyFromEnvironment), as before. Client.Transport.Proxy calls what was set last.
func SetProxy(fn func(*http.Request) (*url.URL, error))

// package main (cmd/tradecraft-desktop)
// proxyFunc is the proxy for a URL from the desktop's prefs: nil for "", an error for one that isn't
// http, https or socks5 with a host.
func proxyFunc(raw string) (func(*http.Request) (*url.URL, error), error)
// applyProxy sets it through httpx.SetProxy; called at launch and when the pref changes.
func applyProxy(raw string) error
```

- [ ] **Step 1: Write the failing tests:** `TestProxyFuncKinds` (`http://h:8080`, `https://h`, `socks5://u:p@h:1080` accepted; `ftp://h`, `h:8080`, `http://` refused with a message); `TestRequestsGoThroughTheProxy` (an `httptest` proxy counts a provider's request, a live socket's dial and Deriv's socket's dial); `TestAWebhookGoesThroughTheProxy` (the alert webhooks share `httpx.Client.Transport`, `alerts/webhook.go` and `server.go`'s client: decision 18 sends them through it too, P); `TestClearingTheProxyGoesDirect`; `TestAProxyThatRefusesSaysSo` (a closed port: the load's error names the proxy); `TestTheEnvironmentStillCounts` (no pref, `HTTPS_PROXY` set).
- [ ] **Step 2: Run** `go test ./internal/httpx/ ./internal/providers/ ./internal/desktop/live/ ./cmd/tradecraft-desktop/ -run 'Proxy|Requests|Webhook|Clearing|Environment'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/providers/... ./internal/desktop/live/... ./cmd/tradecraft-desktop/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Desktop: send data requests and sockets through a proxy"`

---

### Task L8: Where the three are switched

**Files:**
- Create: `internal/desktop/shell/desktopsettings.go`, `desktopsettings_test.go`, `cmd/tradecraft-desktop/desktopmenu.go`
- Modify: `internal/desktop/macmenu/menu.go` (`ThemeSystem`), `menu_darwin.go`, `cmd/tradecraft-desktop/menu.go`, `internal/desktop/shell/mainmenu.go` (the rows, shown only when `Config.Desktop` is set), `internal/desktop/shell/shell.go` (`Config.Desktop`)

**Interfaces:**
- Consumes: `appearance`, `autostart`, `applyProxy` (through `Config.Desktop`), `DesktopPrefs`, `ShowTheme`.
- Produces:

```go
// Config gains Desktop: what only the desktop app has. nil in the page, which shows none of it.
type DesktopHooks struct {
	FollowSystem func(on bool)          // starts or stops the watch
	LoginItem    func() (bool, error)   // autostart.Enabled for this executable
	SetLoginItem func(on bool) error
	SetProxy     func(raw string) error // applyProxy
}
```

Where each is (P until [D] of LM3 says otherwise): the macOS menu's Color theme gets System above Dark and Light, as section 22 has it, checked while followed, with Dark and Light unchecked; on Windows and Linux the main menu's "Dark theme" row becomes a "Color theme" row with a submenu of the same three; the main menu gets a "Launch at login" switch row and a "Proxy…" row that opens a small dialog with one field, Cancel and Ok, in the kit's dialog sizes (section 1.5). The page's main menu is unchanged.

- [ ] **Step 1: Read [D]** and change the places above to where TradingView Desktop has them, in this task's code and this plan's text.
- [ ] **Step 2: Write the failing tests:** `TestColorThemeSystemIsChecked`; `TestPickingDarkStopsFollowing` (and writes `settings.theme` as today); `TestTheLoginRowShowsTheEntry` (a fake `LoginItem` true: the switch is on; a click calls `SetLoginItem(false)` once); `TestALoginErrorIsAToast`; `TestProxyDialogRefusesABadURL` (the field's error, nothing applied); `TestProxyDialogApplies` (`SetProxy` once, the pref written); `TestThePageShowsNone` (`Config.Desktop` nil: no row, no submenu); macmenu `TestTheMenuBarIsTheTable` updated for System.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ ./internal/desktop/macmenu/ ./cmd/tradecraft-desktop/ -run 'ColorTheme|PickingDark|Login|Proxy|ThePageShows|MenuBar'`. Expected: FAIL.
- [ ] **Step 4: Implement,** with golden images of the main menu with the new rows and of the proxy dialog, both themes.
- [ ] **Step 5: Run** the three packages and the golden job. Expected: PASS once the goldens are drawn and looked at.
- [ ] **Step 6: Commit** `git commit -m "Desktop: Color theme › System, Launch at login and Proxy in the menus"`

---

### Task L9: Checks on macOS and Windows

**Files:**
- Modify: `docs/superpowers/specs/tradingview-ui-measurements.md` ([D]'s "TradeCraft beside it" table)

- [ ] **Step 1: Check by hand on macOS** (under `caffeinate -di`): System followed while System Settings switches Light and Dark; the browser at `/` and the page at `/app` keep their theme; Launch at login on, log out and in, the window opens; off, it doesn't; a proxy (`mitmproxy` or a local `tinyproxy`) sees the chart's requests and Binance's socket.
- [ ] **Step 2: The same on Windows** with the owner, or listed in the pull request as the owner's to do.
- [ ] **Step 3: Compare** the menus and the proxy dialog with TradingView Desktop's ([D]) and list the differences in the pull request.
- [ ] **Step 4: Commit** `git commit -m "Measurements: the desktop's own settings beside TradingView Desktop's"`

---

### Task L9a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)")

- [ ] **Step 1: Write** how to follow the system's theme, turn launch at login on, and set a proxy, with the menu each is in on a Mac and elsewhere, that the browser and the page keep their own theme, that macOS 13 and later notify once when launch at login is turned on, and that the proxy also carries alert webhooks.
- [ ] **Step 2: Check** each named menu row on a temp `-home` and `-port 0`.
- [ ] **Step 3: Commit** `git commit -m "README: the desktop's theme, launch at login and proxy"`

## Self-review notes

- **Checked in the code:** `macmenu.Command` is a fixed table (`Settings`, `ThemeDark`, `ThemeLight`, Edit's six) with `TestTheMenuBarIsTheTable`; `cmd/tradecraft-desktop/menu.go` maps it to `shell.Command`; `Prefs` keeps unknown keys in `Extra`; `applyTheme` keeps the host so popups stay open; `go.mod` has `golang.org/x/sys` and, indirectly, `godbus/dbus/v5`.
- **Open on purpose:** where TradingView Desktop puts launch at login and the proxy is [D]'s; L8's first step moves the rows there.
