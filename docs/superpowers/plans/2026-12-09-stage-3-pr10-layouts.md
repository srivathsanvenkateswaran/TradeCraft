# Stage 3, PR 10: Named Layouts Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** TradingView's named layouts: the Save button with its unsaved mark, the Manage layouts menu (save, rename, make a copy, create new, load, autosave, recently used), the save, rename and load dialogs, the question before leaving unsaved changes, `⌘S` and `.`, the page's address `/app/chart/<id>/` and its title with the layout's name, indicator pane heights kept in the layout, and drawings' three sync modes (off, in layout, global).

**Architecture:** A `book` in the shell does every layout action through `layouts.Edit`, `SetOpen`, `Save`, `Discard` and `Ensure`, each one `State.Update`; the store derives the mirror. A shell is bound to one layout id: `Config.LayoutID` when the desktop gives one (PR 11's tabs), else the id it found open when it started, or that its page's address named; opening another layout rebinds it and sets `layoutId`. Nothing else moves `layoutId` (decision 1). The header's Save button and Manage layouts chevron are registered items; the dialogs are kit dialogs. The page reads a layout id from its address and is told the address to show when the open layout changes.

**Tech Stack:** Go 1.27.1, the kit, `internal/desktop/layouts` (PR 3), slots (PR 5), stage 1c's page (`internal/webclient/address.go`, `internal/webapp`, `cmd/tradecraft-web`, `shell/title.go`).

**Spec:** overview decisions 1, 13, 14, 23 and 24, H1, Review Focus 1; measurements [A] (Save, the menu, the dialogs, the question, the address), 2 (Layout setup at 957.3, Save 65 × 38 with its second line, Manage layouts 24 × 38), 12 (`⌘S`, `.`), 28 (the page's address and title); stage 2 overview decision 26 (pane heights left to stage 3).

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-3-10-layouts`, cut from `main` once PR 5 has merged (track C).
- Every layout action is one `State.Update`. Opening a layout writes `layoutId` and its `opened`; it copies no charts anywhere.
- A state without `layouts` gets them from its first layout edit (`layouts.Edit` runs `Ensure`), as decision 1 says.
- The page's address never holds anything but a layout id, a symbol and an interval.

## Review Focus

- **The browser edits its layout** (overview, 1). Today's browser version, loaded on A, PATCHes `panes` with its header. Expected: the store puts them in `layouts.A`, and a shell bound to A shows them at its next frame. Task L37 `TestTheBrowserEditsItsLayout`.
- **Deleting the open layout, or the last one.** Expected: deleting the open layout opens the most recently used other one; deleting the only one leaves an Unnamed layout with the same charts and no entry (P until [A]). Task L37 `TestDeletingTheOpenLayout`, `TestDeletingTheLastLayout`.
- **An address for a layout that isn't there.** Expected: the page opens the state's open layout, shows the address of that one, and says so in a toast in our words. Task L41 `TestAnUnknownLayoutInTheAddress`.
- **Unsaved changes and a window that closes.** Autosave off, changes made, the window or tab closes. Expected: the working copy is in the file (a crash loses nothing); the next launch shows the unsaved mark. Task L40 `TestUnsavedChangesSurviveAClose`.

---

### Task L37: The book: open, save, rename, copy, create, delete

**Files:**
- Create: `internal/desktop/shell/layoutbook.go`, `layoutbook_test.go`
- Modify: `internal/desktop/shell/shell.go` (`Config.LayoutID`; the bound id), `view.go` (`viewOf` through `layouts.OpenOf(st, s.layoutID)`)

**Interfaces:**
- Consumes: `layouts.OpenOf`, `Edit`, `SetOpen`, `Save`, `Ensure`, `NewID`, `Unnamed`, `state.Layouts`.
- Produces:

```go
// Config gains:
LayoutID string // the layout this shell shows; "" is the one open when it starts (layoutId), bound from then on

type book struct{ /* the dialogs' state */ }
func (s *Shell) openLayout(id string)               // rebinds the shell and SetOpen, one update; nothing copied
func (s *Shell) saveLayout()                        // with a name already: writes layouts[id]; without: the save dialog
func (s *Shell) saveLayoutAs(name string)           // a new id (NewID, checked against the state's) with this layout's working copy, opened
func (s *Shell) renameLayout(name string)
func (s *Shell) copyLayout()                        // "<name> copy" as [A] names it, opened
func (s *Shell) newLayout()                         // one chart with the active chart's symbol and interval (P until [A])
func (s *Shell) deleteLayout(id string)
func (s *Shell) recentLayouts(n int) []layouts.Open // by Opened, newest first: recently used, not recently changed
```

- [ ] **Step 1: Write the failing tests:** `TestWithoutLayoutsTheWindowIsUnnamed`; `TestSaveAsMakesTheEntry` (one `Update`: `layouts` with one entry, `layoutId` it, `name` the typed one); `TestSaveWritesTheEntry`; `TestRename`; `TestCopyOpensTheCopy`; `TestNewLayoutHasOneChart`; `TestOpenLayoutOnlyRebinds` (A to B: one `Update`; `layoutId` B; `layouts.A` byte for byte as before; the shell shows B); `TestTheBrowserEditsItsLayout`; `TestAShellStaysOnItsLayoutWhenAnotherIsOpened` (two shells bound to A; the other opens B: this one still shows and edits A); `TestDeletingTheOpenLayout`; `TestDeletingTheLastLayout`; `TestRecentIsByOpened`; `TestTheFirstEditMakesTheUnnamedLayout`; `TestAnotherWindowsLayoutIsLeftAlone` (a shell with `Config.LayoutID` B and the open layout A: its edits go to `layouts.B` only).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'Unnamed|SaveAs|SaveWrites|Rename|Copy|NewLayout|OpenLayout|BrowserEdits|StaysOnItsLayout|Deleting|RecentIs|FirstEdit|AnotherWindows'`. Expected: FAIL.
- [ ] **Step 2a: Move the per-chart edits to `layouts.Edit`.** PR 5 left the shell's `change` (and the writes built on it: symbol, interval, type, scales, indicators) writing the top-level `panes` at the chart's index, which `SettleMirror` routes into the open layout. Decision 1 says new builds never write the mirror, and a shell bound to a layout other than the open one (`Config.LayoutID`) needs its edits in its own layout: make `change` edit `layouts[id].panes[i]` through `layouts.Edit`, one update as before. The tests of PR 5 that read the top-level `panes` after an edit read the layout instead.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/shell/...` and `go test -race ./internal/desktop/shell/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Shell: named layouts: open, save, rename, copy, create and delete"`

---

### Task L38: The Save button and the Manage layouts menu

**Files:**
- Create: `internal/desktop/shell/savebutton.go`, `savebutton_test.go`, `internal/desktop/icons/src/save.svg` and the menu's icons
- Modify: `internal/desktop/icons/icons_gen.go`

**Interfaces:**
- Consumes: `addHeaderItem` (`rightGroup`, after Layout setup), `addBinding` (`⌘S` "Save chart layout" and `.` "Load chart layout", measured, section 31.7), the book, `Settings.Autosave`.

Measured, section 31.1 and 31.8: Save is 65 × 38 (padding 0 6 0 5, "Save" 14px; the second line "Save" 10px/10px #2962ff while unsaved), its tooltip the button's full label with ⌘ + S on two lines; Manage layouts is 24 × 38 with an 8 × 4 chevron, hover square 20 × 34; both in one 89-wide group after Layout setup. A visitor's menu, 200.9 wide under the chevron: Save layout (⌘ S) · Download chart data… — Create new layout… — Open layout… (the key cap "."); [A] has the signed-in rows.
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

Each layout has its own draft (decision 13), so the question is about this shell's layout only. It ([A]; P: "Save", "Don't save", "Cancel" in a kit dialog, our words for its sentence) comes before this shell opens, creates or deletes another layout. "Save" is `layouts.Save` and "Don't save" `layouts.Discard`, each in the same update as the opening.

- [ ] **Step 1: Write the failing tests:** `TestAutosaveOffWritesTheDraft`; `TestTwoLayoutsKeepTheirDrafts`; `TestLeavingAsksWhenUnsaved`; `TestSaveThenLeave`; `TestDontSaveThenLeave` (the old layout's entry unchanged; one `Update`); `TestCancelStays`; `TestNoQuestionWithAutosave`; `TestUnsavedChangesSurviveAClose`.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'AutosaveOff|KeepTheirDrafts|LeavingAsks|SaveThenLeave|DontSave|CancelStays|NoQuestion|SurviveAClose'`. Expected: FAIL.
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
// OnAddress is told the page's address when the page's shell opens another layout: "/app/chart/<id>/",
// or "/app/" for a state without layouts. nil on the desktop.
OnAddress func(path string)
// Initial gains Layout string.
```

- [ ] **Step 1: Write the failing tests:** `webclient`: `TestParseAddressReadsTheLayout`, `TestAnOddLayoutIdIsNone`; `webapp`: `TestTheChartPathServesThePage` (`/app/chart/AbCd1234/` and without the slash: the page, not a 404; `/app/chart/../x` is a 404); `shell`: `TestTheAddressOpensItsLayout` (the shell bound to it; one `Update` of `layoutId`), `TestAnUnknownLayoutInTheAddress`, `TestOpeningALayoutTellsTheAddress`, `TestSymbolAndIntervalStillApply` (`/app/chart/A/?symbol=X` opens A with X on its active chart); `TestTheTitleHasTheLayoutsName` (section 28's form, with the layout's name where "TradeCraft" stands today; "TradeCraft" for an Unnamed layout); `TestRenamingChangesTheTitle`.
- [ ] **Step 2: Run** `go test ./internal/webclient/ ./internal/webapp/ ./internal/desktop/shell/ -run 'ParseAddress|OddLayoutId|ChartPath|AddressOpens|UnknownLayoutIn|TellsTheAddress|StillApply|TitleHas|RenamingChanges'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the three packages and `GOOS=js GOARCH=wasm go build ./cmd/tradecraft-web/`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Page: an address per layout, /app/chart/<id>/, and the layout's name in the title"`

---

### Task L42: Pane heights in the layout, and the checks

**Files:**
- Create: `internal/desktop/shell/golden_cases_layouts_test.go`, `exit_layouts_test.go`
- Modify: `internal/desktop/shell/studies.go` and `undo.go`, where stage 2's `scalesEntry` takes a pane drag (heights read from and written to `Pane.Heights`); `internal/desktop/chart/panes.go` (`PaneOwners`, stage 2's `paneOwners` made public)

**Interfaces:**
- Consumes: stage 2's `Chart.PaneWeights`, `SetPaneWeights`, `Scales`, `ApplyScales`, `scalesEntry`; `state.Pane.Heights` (`PaneHeights`).
- Produces: `func (c *Chart) PaneOwners() []string`: the owner of each pane `PaneWeights` returns, in the same order, "" for the price pane.

From stage 2's code: the chart keeps each pane's share for the window's life, keyed by the uid of the indicator that owns the pane, not by its place (`followPanes`: a pane that stays keeps its share, one that goes is remembered, one that comes back gets its share again, a new one gets the default share). So heights survive a symbol change, an indicator hidden and shown, and another indicator added or removed, and a height change is an undo entry (a `ScaleState` with the weights and their owners). The layout keeps the same: a pane drag's release, and its undo or redo, writes `heights.<uid>` of that chart's pane in the layout, with `""` for the price pane, by pairing `PaneWeights` with `PaneOwners`; one update with the undo entry. A layout opened gives each slot's chart its `heights` by owner through `SetPaneWeights`, a uid the chart has no pane for passed over and a pane `heights` doesn't name given the default share. An indicator added or removed writes nothing and keeps the others' heights, as the chart does; the next drag writes the panes the chart has then. A positional `heights` list (`PaneHeights.List`) is read by place against `PaneOwners` when the chart first lays out with that many panes, and the next write replaces it with the object form; today's browser version writes no heights, so only an older file has one. Today's browser version keeps `heights` without reading it (PR 3's L10).

- [ ] **Step 1: Write the failing tests:** `TestAPaneDragWritesHeightsByOwner` (an RSI and a MACD: `heights` has `""`, the RSI's uid and the MACD's; from stage 2's code); `TestHeightsAreReadOnOpenByOwner` (`heights` written in another order than the panes: each pane gets its own); `TestAddingAnIndicatorKeepsTheOthersHeights` (replaces `TestAddingAnIndicatorDropsHeights`: the RSI's share is kept and the new pane has the default; from stage 2's code); `TestRemovingAnIndicatorKeepsTheOthersHeights`; `TestHeightsSurviveASymbolChange`; `TestHeightsSurviveHidingAndShowing`; `TestUndoOfAPaneDragWritesTheHeightsBack`; `TestAPositionalHeightsListIsTranslatedByOwner` (`[1, 0.5]` on a chart with one RSI: the RSI's share is 0.5, and the next drag writes the object form); `TestTheBrowsersPanesKeepTheirHeights` (the browser's PATCH of `panes` with `heights` as it got them: the shell's heights unchanged); `TestACopiedLayoutKeepsHeightsAndPaneDrawings` (Make a copy keeps the uids, so `heights` and the drawings' `pane` keys still name the copy's indicators); `TestExitLayouts` (save as, change, rename, copy, create, load from the dialog, delete, with autosave on and off, reopen the shell on the same store after each: what it shows is what was saved; the browser's fixture opens the open layout's charts).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'PaneDragWrites|HeightsAreRead|KeepsTheOthersHeights|HeightsSurvive|PaneDragWritesTheHeightsBack|PositionalHeights|KeepTheirHeights|CopiedLayoutKeeps|ExitLayouts'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Compare** the button, the menu and the dialogs with tradingview.com in both themes ([A]); list what differs in the pull request.
- [ ] **Step 5: Commit** `git commit -m "Layouts: pane heights kept, golden images and exit checks"`

---

### Task L54: Drawings' three sync modes (H1)

**Files:**
- Create: `internal/desktop/shell/drawscope.go`, `drawscope_test.go`, `internal/desktop/icons/src/sync-drawings.svg` (the globe) and its menu's icons
- Modify: stage 2's `internal/desktop/shell/drawings.go` (`editDrawings` writes where a drawing is kept), `undo.go` (a drawing entry names where), `drawbar.go` (the globe button at its place in the column, from [A]), `drawmenu.go` (a drawing's "Sync globally" and the other modes, as [A] has the rows), `slot.go` (each slot's drawings are the three lists for its symbol), `internal/desktop/icons/icons_gen.go`

**Interfaces:**
- Consumes: `slotView.ChartDrawings`, `LayoutDrawings`, `Drawings` (global); `state.Settings.DrawingsSync`; `layouts.Edit`; stage 2's `editDrawings`, `undoEntry`, `Chart.SetDrawings`.
- Produces:

```go
// drawScope is where a drawing is kept.
type drawScope uint8
const (
	scopeChart  drawScope = iota // sync off: layouts[id].panes[i].drawings, this chart alone
	scopeLayout                  // in layout: layouts[id].drawings[symbol], every chart of the symbol in the layout
	scopeGlobal                  // global: the top-level drawings[symbol], every chart of every layout, and today's browser
)
// setDrawingScope moves a drawing to scope, keeping its id: one update, one undo entry.
func (s *Shell) setDrawingScope(sl *slot, id string, to drawScope)
```

Rules (H1): a chart shows its own drawings, its layout's of its symbol, and the global ones of its symbol, in that order under each other; a new drawing goes where `settings.drawingsSync` says (absent: global, P until [A]); the globe button sets that key for new drawings (one update); "Sync globally" moves a drawing to the global list, and so out of the layout's or the chart's; moving a drawing out of global removes it from other layouts; an edit of a drawing writes the list it is in and no other; an undo entry names the scope and, for a chart's own, the pane. Hit testing, selection and the toolbar treat the three lists as one. From stage 2's code, a drawing may carry `pane`, the uid of the indicator whose pane it is drawn in (absent: the price pane); it isn't drawn on a chart without that indicator, and today's browser version neither draws nor hits it but keeps the key. A move between scopes, a save, a copy of the layout and the browser's round trip keep `pane` as it is. Removing an indicator removes its pane's drawings in the same update and the same undo entry (stage 2's `paneDrawingsGone`, `undoEntry.Others`); here that takes them from all three lists, the chart's own, the layout's and the global ones, and undo puts each back in its own list.

- [ ] **Step 1: Read [A]'s globe and menu rows** and set the default for new drawings to what a new account has, if [A] found it.
- [ ] **Step 2: Write the failing tests:** `TestAChartShowsItsLayoutsAndGlobalDrawings`; `TestAnOffDrawingIsOnOneChart` (two charts of BTCUSDT: only the first has it); `TestAnInLayoutDrawingIsntInAnotherLayout`; `TestAGlobalDrawingIsInEveryLayout`; `TestTheGlobeSetsTheModeForNewDrawings` (one `Update` of `settings.drawingsSync`); `TestSyncGloballyMovesTheDrawing` (out of `layouts[id].drawings`, into `drawings`, same id, one `Update`); `TestAnEditWritesOnlyItsList`; `TestUndoOfAMoveBetweenScopes`; `TestTheBrowsersDrawingsAreGlobal` (a state from today's browser: every drawing shows on every chart of its symbol, as before); `TestAMoveBetweenScopesKeepsThePane` (from stage 2's code); `TestRemovingAnIndicatorRemovesItsPaneDrawingsInEveryScope` (an RSI with one drawing in its pane in each scope: one `Update`, one undo entry; undo puts each back in its list; from stage 2's code); goldens of the globe's menu, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'ShowsItsLayouts|OffDrawing|InLayoutDrawing|GlobalDrawing|TheGlobe|SyncGlobally|AnEditWritesOnly|BetweenScopes|BrowsersDrawingsAreGlobal|KeepsThePane|PaneDrawingsInEveryScope'`. Expected: FAIL.
- [ ] **Step 4: Implement;** `go generate ./internal/desktop/icons`.
- [ ] **Step 5: Run** `go test ./internal/desktop/shell/...` and stage 2's exit checks (`go test ./internal/desktop/shell/ -run Exit`). Expected: PASS.
- [ ] **Step 6: Compare** the globe and its menu with tradingview.com, signed in, in both themes ([A]); list what differs in the pull request.
- [ ] **Step 7: Commit** `git commit -m "Drawings: off, in layout and global, as TradingView syncs them"`

---

### Task L42a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)", the page's section, "Your data")

- [ ] **Step 1: Write** Save and the Manage layouts menu, `⌘S` and `.`, autosave, the page's address per layout, drawings' three sync modes, that today's browser version opens the layout last opened with its global drawings, and that a browser tab left open while a layout is opened elsewhere must be reloaded.
- [ ] **Step 2: Check** each on a temp `-home` and `-port 0`, and open `/app/chart/<id>/` in Chrome.
- [ ] **Step 3: Commit** `git commit -m "README: named layouts"`

## Self-review notes

- **Checked in the code:** stage 2's drawings are a list per symbol in the top-level `drawings`, which `editDrawings` writes; stage 1c's `Config.Initial{Symbol, TF}`, `openInitial`, `OnTitle` and `ParseAddress(query)`; `webapp.Handler` serves `/app`, `/app/` and its files; stage 2's plan has `PaneWeights` and `SetPaneWeights` (its Task D66); from stage 2's code, the chart keeps them by owner (`paneW`, `paneWOwn`, `paneWGone`, `followPanes` in `chart/panes.go`), `ScaleState` carries the weights and owners, and a pane drag is a `scalesEntry` without a label.
- **Left open on purpose:** the button's, the menu's and the dialogs' look ([A], measured again in L38's and L39's first steps).
