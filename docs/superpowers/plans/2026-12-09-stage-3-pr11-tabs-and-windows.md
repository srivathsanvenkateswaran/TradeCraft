# Stage 3, PR 11: Tabs and Windows on the Desktop Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** TradingView Desktop's tabs and windows: a tab strip in the title bar, ⌘T, ⌘W, ⌘N and ⇧⌘T, tabs dragged to reorder or out to a new window, windows on any display restored where they were at the next launch, and symbol, interval, date range and crosshair sync across tabs and windows.

**Architecture:** A tab is one `shell.Shell` bound to one layout id (`Config.LayoutID`). A window is a Gio `app.Window` with its own goroutine, a tab strip from `internal/desktop/tabs`, and its tabs' shells, of which only the shown one is laid out; the others are hidden and stop their live feeds. All shells of the process share one `state.Store`, one `Data` and one `SharedPrefs` over `desktop.json`, which also keeps the windows, their frames and their tabs. `internal/desktop/nativewin` is the cgo part: the title bar drawn into on macOS and Windows, and a window's frame read and set on its display. The tab with the keyboard names the open layout. A `shell.Link` carries sync events between the shells.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3` (`app.Window`, `app.ViewEvent`, `system.ActionMove`), cgo on macOS (AppKit), `golang.org/x/sys/windows` on Windows.

**Spec:** parity design ("Tabs, several windows, windows on several monitors, restoring them at launch", "Symbol, interval, date range and crosshair sync across tabs and windows", desktop only; "What differs per surface"); desktop design ("Who writes the data folder": a second launch raises the window; "Window and panel sizes … in `data/desktop.json`"); overview decisions 14, 15 and 16, "Performance budgets"; measurements [D] (LM3), 22 (the macOS menu: New tab ⌘T, New window ⌘N, the closed tab's undo ⇧⌘T).

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-3-11-tabs-windows`, cut from `main` once PR 10 has merged (track C).
- Desktop only. `internal/desktop/tabs` and `internal/desktop/nativewin` are never imported by the shell. What the shell gains (`Config.LayoutID` from PR 10, `Config.Link`, `Config.SharedPrefs`, `SetHidden`) builds for the page and is unused there.
- One `State.Update` per tab action that changes the state (a new tab's layout, a focus that moves the open layout). Window frames and tabs go to `desktop.json`, never to `state.json`.
- Every window's goroutine calls only its own shells; `SharedPrefs` and `Link` are the only shared values and are safe for that.
- A second launch raises the window that last had the keyboard.

## Review Focus

- **Two tabs write their own layouts** (overview, 1). Tab 1 on A and tab 2 on B in two windows; each edits. Expected: A's edits in A, B's in B; the top-level keys are the focused tab's layout's. Task L44 `TestTwoTabsWriteTheirOwnLayouts`.
- **Two tabs on the same layout.** Expected: allowed, as TradingView Desktop allows it ([D]; P); they show the same panes and each change is seen by the other at its next frame. Task L44 `TestTwoTabsOnOneLayout`.
- **A display that is gone at the next launch.** Expected: a window whose saved frame is on no display opens on the main one at its saved size, clamped to it. Task L44 `TestAWindowOnAGoneDisplayComesBackOnTheMain`.
- **Closing the last tab, the last window, and quitting with unsaved changes.** Expected: ⌘W on the last tab closes the window; the last window closing quits on Windows and Linux and stays in the Dock on a Mac as TradingView Desktop does ([D]); each shell's `Close` runs once, the state is closed after all of them. Task L46 `TestTheLastTabClosesTheWindow`, Task L44 `TestQuitClosesEveryShellOnce`.
- **A hidden tab's charts** keep their view and come back loaded. Task L44 `TestAHiddenTabStopsItsFeeds`, `TestAShownTabReloadsWhatIsStale`.

---

### Task L43: The title bar and a window's frame (spike, then the hook)

**Files:**
- Create: `internal/desktop/nativewin/nativewin.go`, `nativewin_darwin.go` (cgo), `nativewin_windows.go`, `nativewin_other.go`, `nativewin_test.go`, `docs/desktop-tabs-spike.md`

**Interfaces:**
- Consumes: Gio's `app.ViewEvent` (`AppKitViewEvent.View`, `Win32ViewEvent.HWND`), `app.Decorated(false)`, `system.ActionMove`.
- Produces:

```go
// Insets is the room the system keeps in the window's top strip: the traffic lights on a Mac, nothing on
// Windows (the app draws its own buttons), the whole strip on Linux (the system's title bar stays).
type Insets struct{ Left, Right, Top float32 } // dp
// Install makes the window's title bar the app's to draw in, as decision 15 says, and returns the insets.
func Install(v app.ViewEvent) Insets
type Rect struct{ X, Y, W, H int } // points of the display the window is on, top left
func Frame(v app.ViewEvent) (Rect, bool)
func SetFrame(v app.ViewEvent, r Rect) bool
func Displays() []Rect // the main display first
```

- [ ] **Step 1: Spike** (one day at most, recorded in `docs/desktop-tabs-spike.md`): on macOS, `titlebarAppearsTransparent`, `titleVisibility = hidden` and `NSWindowStyleMaskFullSizeContentView` on Gio's window, with the traffic lights where [D] has them and Gio drawing under them, a drag on the strip moving the window (`system.ActionMove`); on Windows, `app.Decorated(false)` with our minimise, maximise and close buttons, Aero snap and a double-click maximising; frames read and set on two displays. If a part fails, decision 15's fallback (a strip under the system's title bar) is taken for that OS and the overview's decision is changed in this commit.
- [ ] **Step 2: Write the failing tests:** `TestFrameRoundTrip` (on a Mac test process: set and read a window's frame); `TestDisplaysHasTheMain`; `TestInsetsOnEachOS` (by build tag: the Mac's left inset is the traffic lights' width from [D]); `TestOtherOSesDoNothing`.
- [ ] **Step 3: Run** `go test ./internal/desktop/nativewin/` (under `caffeinate -di`). Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the package on macOS, and `GOOS=windows go vet`, `GOOS=linux go vet`. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Desktop: draw in the title bar and read and set a window's frame"`

---

### Task L44: Many windows, each with its tabs' shells, restored at launch

**Files:**
- Create: `cmd/tradecraft-desktop/windows.go`, `windows_test.go`, `internal/desktop/shell/sharedprefs.go`, `sharedprefs_test.go`, `hidden.go`, `hidden_test.go`
- Modify: `cmd/tradecraft-desktop/run.go` (opens the saved windows, or one), `raise.go` (raises the last focused), `menu.go` (the menu's commands go to the focused window's shown shell), `internal/desktop/shell/prefs.go` (`Prefs.Windows`), `shell.go` (`Config.SharedPrefs`)

**Interfaces:**
- Consumes: `nativewin`, `shell.New`, `Config.LayoutID`, `layouts.SwitchTo`.
- Produces:

```go
// package shell
// SharedPrefs is one desktop.json for every shell of the process.
type SharedPrefs struct{ /* the keeper, a mutex */ }
func OpenSharedPrefs(store PrefsStore) *SharedPrefs
func (p *SharedPrefs) View(fn func(*Prefs))
func (p *SharedPrefs) Change(fn func(*Prefs) bool)
func (p *SharedPrefs) Close()
// Config gains SharedPrefs, used instead of Prefs when set.

type WindowPrefs struct {
	Frame  [4]int            // x, y, w, h in points: "frame"
	Mode   string            // "windowed", "maximized" or "fullscreen": "mode"
	Tabs   []string          // layout ids, in the strip's order: "tabs"
	Active int               // "active"
	Extra  map[string]json.RawMessage
}
// Prefs gains Windows []WindowPrefs: "windows". Prefs.Window stays, read when Windows is absent.

// SetHidden hides the shell's tab: its feeds stop and it asks for no frame; shown again, it loads again what
// is stale and starts its feeds.
func (s *Shell) SetHidden(hidden bool)

// package main
type deskWindow struct{ /* app.Window, its strip, its tabs, its insets */ }
type deskTab struct{ layout string; sh *shell.Shell }
```

Rules: at launch every saved window opens with its tabs (a tab's shell is made when the tab is first shown); a state's open layout that no saved tab shows gets a tab in the first window; a window's frame is written when it moves or is resized and at quit; the window or tab that gets the keyboard makes its layout the open one with `layouts.SwitchTo`, when it isn't already (one update), unless autosave is off: then the tab writes its layout's entry directly and the unsaved mark and question are only the open layout's (P).

- [ ] **Step 1: Write the failing tests:** `shell`: `TestSharedPrefsAreOneFile` (two shells' changes both in the saved JSON); `TestHiddenAsksForNoFrames`; `TestAHiddenTabStopsItsFeeds`; `TestAShownTabReloadsWhatIsStale`; `cmd/tradecraft-desktop` with a fake window maker: `TestLaunchOpensTheSavedWindows`; `TestAWindowOnAGoneDisplayComesBackOnTheMain`; `TestTheOpenLayoutGetsATab`; `TestFocusMovesTheOpenLayout` (one `Update`); `TestTwoTabsWriteTheirOwnLayouts`; `TestTwoTabsOnOneLayout`; `TestQuitClosesEveryShellOnce`; `TestASecondLaunchRaisesTheLastFocused`; `TestTheMenuGoesToTheFocusedTab`.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ ./cmd/tradecraft-desktop/ -run 'SharedPrefs|Hidden|ShownTab|Launch|GoneDisplay|OpenLayoutGets|FocusMoves|TwoTabs|QuitCloses|SecondLaunch|MenuGoesTo'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/... ./cmd/tradecraft-desktop/...` and `go test -race` on both. Expected: PASS.
- [ ] **Step 5: Measure** on the reference Mac: one window with 4 charts, then 4 more tabs of 4 charts each, hidden: footprint over the one-tab window; record in `docs/desktop-perf.md` against the overview's 40 MB a tab.
- [ ] **Step 6: Commit** `git commit -m "Desktop: many windows with a shell per tab, restored where they were"`

---

### Task L45: The tab strip

**Files:**
- Create: `internal/desktop/tabs/strip.go`, `strip_test.go`, `internal/desktop/icons/src/tab-close.svg`, `tab-new.svg`, and the Windows caption buttons' (minimise, maximise, restore, close)
- Modify: `cmd/tradecraft-desktop/windows.go` (lays out the strip in the title bar's room, the shown shell under it), `internal/desktop/icons/icons_gen.go`

**Interfaces:**
- Consumes: `nativewin.Insets`, the kit's theme and text.
- Produces:

```go
type Tab struct{ Title string; Unsaved bool }
type StripEvent struct {
	Kind  StripKind // Select, Close, New, Move, DragOut, Menu, WindowMove
	Index int
	To    int         // Move
	At    image.Point // DragOut and Menu, in the window
}
type Strip struct{ /* ... */ }
func (s *Strip) Layout(gtx layout.Context, th *kit.Theme, tabs []Tab, active int, in nativewin.Insets) []StripEvent
```

The look is [D]'s: height, the traffic lights' room, a tab's least and most width, padding, title size, the close button, the fills of the active and other tabs in both themes, the + button. A tab's title (P until [D]): the layout's name, and the active chart's symbol after it.

- [ ] **Step 1: Read [D]'s strip rows.**
- [ ] **Step 2: Write the failing tests:** `TestTabsShareTheWidth` (between [D]'s least and most); `TestAClickSelects`; `TestTheCloseButtonOnHoverAndActive` (as [D] has it); `TestThePlusButtonMakesANewTab`; `TestDraggingReorders`; `TestDraggingOutOfTheStrip` (`DragOut` with the point); `TestADragOnTheEmptyStripMovesTheWindow` (`WindowMove`); `TestARightClickAsksForTheMenu`; goldens of the strip with three tabs, both themes, at 1× and 2×, with the Mac's and Windows' insets.
- [ ] **Step 3: Run** `go test ./internal/desktop/tabs/`. Expected: FAIL.
- [ ] **Step 4: Implement;** `go generate ./internal/desktop/icons`.
- [ ] **Step 5: Run** the package; draw the goldens in CI. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Desktop: TradingView Desktop's tab strip"`

---

### Task L46: What tabs do: new, close, reopen, move, drag out, their menu

**Files:**
- Modify: `cmd/tradecraft-desktop/windows.go`, `windows_test.go`, `menu.go`, `internal/desktop/macmenu/menu.go` (New tab ⌘T, New window ⌘N, the closed tab's undo ⇧⌘T, as section 22 has them), `menu_darwin.go`, `menu_test.go`

**Interfaces:**
- Consumes: `tabs.StripEvent`, the book's `newLayout` (through the shell: `Shell.NewLayout()` exported for the desktop), `layouts.NewID`.
- Produces: `macmenu.NewTab`, `NewWindow`, `ReopenTab`; on Windows and Linux the same keys as `Ctrl+T`, `Ctrl+N`, `Ctrl+Shift+T` (P until [D]).

Rules ([D]; P until then): ⌘T opens a tab on a new unnamed layout with one chart of the active chart's symbol and interval (decision 14); ⌘W closes the shown tab, and the window with the last one; ⇧⌘T reopens the last closed tab of this run on its layout; ⌘N opens a window with one new tab; a tab dragged out and let go outside every window opens a window there with it, and let go on another window's strip moves it there; the tab menu's rows are [D]'s.

- [ ] **Step 1: Read [D]'s rows.**
- [ ] **Step 2: Write the failing tests:** `TestCmdTOpensANewLayoutsTab` (one `Update`: a new layout; the tab shows it); `TestTheLastTabClosesTheWindow`; `TestReopenTheClosedTab`; `TestCmdNOpensAWindow`; `TestDragOutMakesAWindow` (its frame at the point); `TestDragOntoAnotherWindowMovesTheTab`; `TestTheTabMenu`; `TestTheMenuBarIsTheTable` (macmenu, with the three items); `TestTheKeysOffTheMac`.
- [ ] **Step 3: Run** `go test ./cmd/tradecraft-desktop/ ./internal/desktop/macmenu/ -run 'CmdT|LastTab|Reopen|CmdN|DragOut|DragOnto|TabMenu|MenuBar|KeysOff'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** both packages. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Desktop: new, close, reopen and move tabs, and drag one out to a window"`

---

### Task L47: Sync across tabs and windows

**Files:**
- Create: `internal/desktop/shell/link.go`, `link_test.go`
- Modify: `internal/desktop/shell/sync.go` (publishes and takes the link's events), `layoutmenu.go` (the across-tabs switches where [D] puts them; P: a section of the Layout setup menu, shown only with a link), `shell.go` (`Config.Link`), `cmd/tradecraft-desktop/windows.go` (one link for the process)

**Interfaces:**
- Consumes: `syncSymbol`, `syncInterval`, `syncCrosshair`, `syncTime`'s date range half; `Prefs.Charts.TabSync`.
- Produces:

```go
// Link carries sync between the shells of one process. Its methods are safe on any goroutine; a shell
// takes what arrived in its next frame, which Publish asks for.
type Link struct{ /* subscribers by shell, a mutex */ }
func NewLink() *Link
type linkEvent struct {
	From     *Shell
	Symbol   string
	Interval string
	Range    string // a range tab's id, or a custom range as "from-to"
	Cross    *struct{ T int64; Price float64; Symbol string } // nil hides
}
func (l *Link) publish(e linkEvent)
func (l *Link) join(s *Shell) (leave func())
```

Rules ([D]; P until then): with a switch of `TabSync` on, the active chart's symbol, interval or date range in one tab is applied to the active chart of every other tab and window, through each one's own `syncSymbol` (so each tab's own sync in its layout applies after it); the crosshair is shown at its time on every chart of the other tabs that are shown; nothing loops back to the tab it came from.

- [ ] **Step 1: Read [D]'s sync rows.**
- [ ] **Step 2: Write the failing tests:** `TestSymbolAcrossTabs` (two shells on one link: the other's active pane gets the symbol, one `Update` each); `TestIntervalAcrossTabs`; `TestDateRangeAcrossTabs`; `TestCrosshairAcrossWindows` (shown only on the shown tabs; no body built); `TestNothingComesBack`; `TestAHiddenTabCatchesUpWhenShown` (the last symbol event applies once on show); `TestSwitchesAreRemembered` (`Prefs.Charts.TabSync`); `TestThePageHasNoLink` (no switches shown without a link).
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'AcrossTabs|AcrossWindows|NothingComesBack|CatchesUp|SwitchesAreRemembered|PageHasNoLink'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** `go test -race ./internal/desktop/shell/... ./cmd/tradecraft-desktop/...`. Expected: PASS.
- [ ] **Step 6: Check by hand** on macOS (two displays if the owner has them) and list the owner's Windows checks in the pull request: open three windows over two displays with tabs, quit, launch: they are back; drag a tab out and back; sync a symbol across; compare the strip, the menu and the behaviour with TradingView Desktop ([D]) and list what differs.
- [ ] **Step 7: Commit** `git commit -m "Desktop: sync of symbol, interval, date range and crosshair across tabs and windows"`

---

### Task L47a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)")

- [ ] **Step 1: Write** tabs and windows, their keys, dragging a tab out, what comes back at launch, and the across-tabs sync switches.
- [ ] **Step 2: Check** each on a temp `-home` and `-port 0`.
- [ ] **Step 3: Commit** `git commit -m "README: tabs and windows"`

## Self-review notes

- **Checked in the code:** `cmd/tradecraft-desktop/run.go` makes one `app.Window` and `runWindow` runs its loop; `raise.go` and `single` raise the running window for a second launch; `view_darwin.go` and `view_windows.go` already take the native view from Gio's `ViewEvent`; `macmenu` has a fixed command table and `TestTheMenuBarIsTheTable`; the shell's prefs keeper is per shell (`openPrefs(cfg.Prefs)`).
- **Decided here:** with autosave off, a tab that isn't the open layout writes its own entry; Linux keeps the system's title bar (decision 15) unless the spike finds a way that Gio supports there.
