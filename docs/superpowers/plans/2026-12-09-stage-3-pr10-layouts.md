# Stage 3, PR 10: Named Layouts Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** TradingView's named layouts: the Save button with its unsaved mark, the Manage layouts menu (save, rename, make a copy, create new, load, autosave, recently used), the save, rename and load dialogs, the question before leaving unsaved changes, `⌘S` and `.`, the page's address `/app/chart/<id>/`, and indicator pane heights kept in the layout.

**Architecture:** A `book` in the shell does every layout action through `layouts.Edit` and `layouts.SwitchTo`, each one `State.Update`. The shell shows the layout `Config.LayoutID` names, or the state's `layoutId` when that is empty (the page, and the desktop until PR 11). The header's Save button and Manage layouts chevron are registered items; the dialogs are kit dialogs. The page reads a layout id from its address and is told the address to show when the open layout changes.

**Tech Stack:** Go 1.27.1, the kit, `internal/desktop/layouts` (PR 3), slots (PR 5), stage 1c's page (`internal/webclient/address.go`, `internal/webapp`, `cmd/tradecraft-web`, `shell/title.go`).

**Spec:** overview decisions 1, 13, 23 and 24, Review Focus 1; measurements [A] (Save, the menu, the dialogs, the question, the address), 2 (Layout setup at 957.3, Save 65 × 38 with its second line, Manage layouts 24 × 38), 12 (`⌘S`, `.`), 28 (the page's address and title); stage 2 overview decision 26 (pane heights left to stage 3).

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-3-10-layouts`, cut from `main` once PR 5 has merged (track C).
- Every layout action is one `State.Update`: opening another layout writes the old one's copy and the new one's mirror together.
- A state without `layouts` gets `layouts` and `layoutId` only from an action that names or adds a layout (Save with a name, rename, make a copy, create new, load) or from a layout-only field (a sync switch other than symbol and crosshair, a splitter); a symbol change on such a state writes only the top-level keys, as today.
- The page's address never holds anything but a layout id, a symbol and an interval.

## Review Focus

- **The browser edits the open layout** (overview, 1). Today's browser version changes the top-level `panes`. Expected: the app shows it at once (it reads the working copy), and the next layout action copies it into `layouts[id]`. Task L37 `TestTheBrowserEditsTheOpenLayout`.
- **Deleting the open layout, or the last one.** Expected: deleting the open layout opens the most recently used other one; deleting the only one leaves an Unnamed layout with the same charts and no entry (P until [A]). Task L37 `TestDeletingTheOpenLayout`, `TestDeletingTheLastLayout`.
- **An address for a layout that isn't there.** Expected: the page opens the state's open layout, shows the address of that one, and says so in a toast in our words. Task L41 `TestAnUnknownLayoutInTheAddress`.
- **Unsaved changes and a window that closes.** Autosave off, changes made, the window or tab closes. Expected: the working copy is in the file (a crash loses nothing); the next launch shows the unsaved mark. Task L40 `TestUnsavedChangesSurviveAClose`.

---

### Task L37: The book: open, save, rename, copy, create, delete

**Files:**
- Create: `internal/desktop/shell/layoutbook.go`, `layoutbook_test.go`
- Modify: `internal/desktop/shell/shell.go` (`Config.LayoutID`), `view.go` (`viewOf` through `layouts.OpenOf(st, s.cfg.LayoutID)`)

**Interfaces:**
- Consumes: `layouts.OpenOf`, `Edit`, `SwitchTo`, `NewID`, `Unnamed`, `state.Layouts`.
- Produces:

```go
// Config gains:
LayoutID string // the layout this shell shows; "" is the state's open one (layoutId)

type book struct{ /* the dialogs' state */ }
func (s *Shell) openLayout(id string)               // SwitchTo, one update
func (s *Shell) saveLayout()                        // with a name already: writes layouts[id]; without: the save dialog
func (s *Shell) saveLayoutAs(name string)           // a new id with the open layout's content, opened
func (s *Shell) renameLayout(name string)
func (s *Shell) copyLayout()                        // "<name> copy" as [A] names it, opened
func (s *Shell) newLayout()                         // one chart with the active chart's symbol and interval (P until [A])
func (s *Shell) deleteLayout(id string)
func (s *Shell) recentLayouts(n int) []layouts.Open // by Updated, newest first
```

- [ ] **Step 1: Write the failing tests:** `TestWithoutLayoutsTheWindowIsUnnamed`; `TestSaveAsMakesTheEntry` (one `Update`: `layouts` with one entry, `layoutId` it, `name` the typed one); `TestSaveWritesTheEntry`; `TestRename`; `TestCopyOpensTheCopy`; `TestNewLayoutHasOneChart`; `TestOpenLayoutSwitches` (A to B: A's entry has A's working copy, the top-level keys are B's); `TestTheBrowserEditsTheOpenLayout`; `TestDeletingTheOpenLayout`; `TestDeletingTheLastLayout`; `TestRecentIsByUpdated`; `TestASymbolChangeWithoutLayoutsWritesOnlyTheTopLevel`; `TestAnotherWindowsLayoutIsLeftAlone` (a shell with `Config.LayoutID` B and the open layout A: its edits go to `layouts.B` only).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'Unnamed|SaveAs|SaveWrites|Rename|Copy|NewLayout|OpenLayout|BrowserEdits|Deleting|RecentIs|WithoutLayoutsWrites|AnotherWindows'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/shell/...` and `go test -race ./internal/desktop/shell/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Shell: named layouts: open, save, rename, copy, create and delete"`

---

### Task L38: The Save button and the Manage layouts menu

**Files:**
- Create: `internal/desktop/shell/savebutton.go`, `savebutton_test.go`, `internal/desktop/icons/src/save.svg` and the menu's icons
- Modify: `internal/desktop/icons/icons_gen.go`

**Interfaces:**
- Consumes: `addHeaderItem` (`rightGroup`, after Layout setup), `addBinding` (`⌘S`, `.`), the book, `Settings.Autosave`.
- Produces: `func (s *Shell) setAutosave(on bool)`.

- [ ] **Step 1: Measure** on tradingview.com, signed in (one agent on the owner's Chrome), what [A] left open about the button and the menu, and add it to [A].
- [ ] **Step 2: Write the failing tests:** `TestTheSaveButton` (its place, its label, the layout's name as [A] shows it); `TestTheUnsavedMark` (autosave off and a change: the second line; autosave on: never); `TestTheMenuRows` ([A]'s rows in order); `TestAutosaveSwitchWrites` (`settings.autosave`, one `Update`); `TestRecentlyUsedInTheMenu`; `TestCmdSSaves`; `TestDotOpensLoad`; `TestTheKeysNotInAField`; goldens of the header's right group with Save, of the menu, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'SaveButton|UnsavedMark|MenuRows|AutosaveSwitch|RecentlyUsed|CmdS|DotOpens|KeysNotIn'`. Expected: FAIL.
- [ ] **Step 4: Implement;** `go generate ./internal/desktop/icons`.
- [ ] **Step 5: Run** the package; draw the goldens in CI. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Shell: the Save button and the Manage layouts menu"`

---

### Task L39: The save, rename and load dialogs

**Files:**
- Create: `internal/desktop/shell/layoutdialogs.go`, `loaddialog.go`, `layoutdialogs_test.go`, `loaddialog_test.go`

**Interfaces:**
- Consumes: the book, `kit.Dialog`, `kit.TextField`, `kit.Table` (or the list the watchlist uses), `Prefs.Charts.LoadSort`.
- Produces: `type loadDialog struct{...}`; `func (s *Shell) openLoadDialog()`.

- [ ] **Step 1: Measure** what [A] left open about the three dialogs, and add it to [A].
- [ ] **Step 2: Write the failing tests:** `TestTheSaveDialogNamesANewLayout`; `TestAnEmptyNameIsRefused`; `TestTheRenameDialogStartsWithTheName`; `TestTheLoadDialogListsTheLayouts` (name, the charts' symbols and grid, the modified time in the chart's time zone, as [A] has the columns); `TestTheLoadDialogSearches`; `TestTheLoadDialogSorts` (and the sort is remembered in `Prefs.Charts`); `TestAClickOpens`; `TestDeleteFromTheLoadDialog`; `TestEscClosesWithoutOpening`; goldens of the three, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'SaveDialog|EmptyName|RenameDialog|LoadDialog|AClickOpens|DeleteFromTheLoad|EscCloses'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the package; draw the goldens in CI. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Shell: the save, rename and load layout dialogs"`

---

### Task L40: Autosave off, and the question before leaving unsaved changes

**Files:**
- Modify: `internal/desktop/shell/layoutbook.go`, `layoutbook_test.go`, `layoutdialogs.go`

**Interfaces:**
- Consumes: `layouts.Open.Unsaved`, `Settings.Autosave`.
- Produces: `func (s *Shell) unsaved() bool`; `func (s *Shell) beforeLeaving(then func())` (asks when unsaved, else runs `then`).

The question ([A]; P: "Save", "Don't save", "Cancel" in a kit dialog, our words for its sentence) comes before opening, creating or deleting another layout. "Don't save" puts the saved copy back into the working copy in the same update as the switch.

- [ ] **Step 1: Write the failing tests:** `TestAutosaveOffKeepsTheSavedCopy`; `TestLeavingAsksWhenUnsaved`; `TestSaveThenLeave`; `TestDontSaveThenLeave` (the old layout's entry unchanged; one `Update`); `TestCancelStays`; `TestNoQuestionWithAutosave`; `TestUnsavedChangesSurviveAClose`.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'AutosaveOff|LeavingAsks|SaveThenLeave|DontSave|CancelStays|NoQuestion|SurviveAClose'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the package. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Shell: autosave off, and the question before leaving unsaved changes"`

---

### Task L41: The page's address per layout

**Files:**
- Modify: `internal/webclient/address.go` (`ParseAddress` reads the path's id), `address_test.go`, `internal/webapp/webapp.go` (serves the page for `/app/chart/<id>/`), `webapp_test.go`, `cmd/tradecraft-web/page.go` (`history.replaceState` with what the shell says), `internal/desktop/shell/title.go` (`Config.Initial.Layout`, `Config.OnAddress`), `shell.go`

**Interfaces:**
- Consumes: stage 1c's `ParseAddress`, `Config.Initial`, `openInitial`, `OnTitle`.
- Produces:

```go
// package webclient
// ParseAddress also returns the layout id of a path /app/chart/<id>/, "" for none. An id that isn't 1 to 32
// letters and digits is none.
func ParseAddress(path, query string) (layout, symbol, interval string)

// package shell: Config gains
// OnAddress is told the page's address when the open layout changes: "/app/chart/<id>/", or "/app/"
// for a state without layouts. nil on the desktop.
OnAddress func(path string)
// Initial gains Layout string.
```

- [ ] **Step 1: Write the failing tests:** `webclient`: `TestParseAddressReadsTheLayout`, `TestAnOddLayoutIdIsNone`; `webapp`: `TestTheChartPathServesThePage` (`/app/chart/AbCd1234/` and without the slash: the page, not a 404; `/app/chart/../x` is a 404); `shell`: `TestTheAddressOpensItsLayout` (one `Update`: `SwitchTo`), `TestAnUnknownLayoutInTheAddress`, `TestOpeningALayoutTellsTheAddress`, `TestSymbolAndIntervalStillApply` (`/app/chart/A/?symbol=X` opens A with X on its active chart).
- [ ] **Step 2: Run** `go test ./internal/webclient/ ./internal/webapp/ ./internal/desktop/shell/ -run 'ParseAddress|OddLayoutId|ChartPath|AddressOpens|UnknownLayoutIn|TellsTheAddress|StillApply'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the three packages and `GOOS=js GOARCH=wasm go build ./cmd/tradecraft-web/`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Page: an address per layout, /app/chart/<id>/"`

---

### Task L42: Pane heights in the layout, and the checks

**Files:**
- Create: `internal/desktop/shell/golden_cases_layouts_test.go`, `exit_layouts_test.go`
- Modify: `internal/desktop/shell/studies.go` or where stage 2's `SetPaneWeights` is called (heights read from and written to `Pane.Heights`)

**Interfaces:**
- Consumes: stage 2's `Chart.PaneWeights`, `SetPaneWeights`; `state.Pane.Heights`.
- Produces: nothing new to call.

A pane drag's release writes `heights` of that chart's pane once (stage 2 kept them for the session, its decision 26); a layout opened sets them; an indicator added or removed drops `heights` (the chart's own split then, P until [A]).

- [ ] **Step 1: Write the failing tests:** `TestAPaneDragWritesHeights`; `TestHeightsAreReadOnOpen`; `TestAddingAnIndicatorDropsHeights`; `TestExitLayouts` (save as, change, rename, copy, create, load from the dialog, delete, with autosave on and off, reopen the shell on the same store after each: what it shows is what was saved; the browser's fixture opens the open layout's charts).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'PaneDragWrites|HeightsAreRead|DropsHeights|ExitLayouts'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Compare** the button, the menu and the dialogs with tradingview.com in both themes ([A]); list what differs in the pull request.
- [ ] **Step 5: Commit** `git commit -m "Layouts: pane heights kept, golden images and exit checks"`

---

### Task L42a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)", the page's section, "Your data")

- [ ] **Step 1: Write** Save and the Manage layouts menu, `⌘S` and `.`, autosave, the page's address per layout, and that today's browser version opens the layout last opened.
- [ ] **Step 2: Check** each on a temp `-home` and `-port 0`, and open `/app/chart/<id>/` in Chrome.
- [ ] **Step 3: Commit** `git commit -m "README: named layouts"`

## Self-review notes

- **Checked in the code:** stage 1c's `Config.Initial{Symbol, TF}`, `openInitial`, `OnTitle` and `ParseAddress(query)`; `webapp.Handler` serves `/app`, `/app/` and its files; stage 2's plan has `PaneWeights` and `SetPaneWeights` (its Task D66).
- **Left open on purpose:** the button's, the menu's and the dialogs' look ([A], measured again in L38's and L39's first steps).
