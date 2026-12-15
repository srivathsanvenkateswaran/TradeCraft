# Stage 4, PR 11: Object Tree, Data Window, the Indicator Editor, Snapshots and Export Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The rail's third page, Object tree and data window: the tree lists the active chart's panes, series, studies and drawings with select, hide (one drawing too), lock and remove; the data window shows every value at the crosshair (⌥D). The indicator editor sits in the Pine Editor's place and edits `custom/` files with a code editor. The header's Take a snapshot downloads or copies the chart's image (⌥⌘S); Export chart data writes a CSV; Import bars reads one; the PTQ tab shows PTQ's status and what it holds.

**Architecture:** Two kit widgets come first, `kit.Tree` (rows with indent, a leading icon, trailing buttons under the pointer, keyboard) and `kit.CodeEditor` (a multi-line text field with line numbers, JavaScript colouring from a small tokenizer, undo, find, tab and indent), each with its gallery entry. The object tree reads the slot's model (studies from `state`, drawings from stage 2's model) and acts through the functions that exist (`setDrawingHidden`, stage 2's lock and remove, the studies' remove). The data window reads `Chart.ValuesAt` at the crosshair's bar. Snapshots render the chart area offscreen (Gio's `gpu/headless` on the desktop, the canvas in the page). Files are opened and saved through PR 7's `Config.Files`.

**Tech Stack:** Go 1.27.1, the kit, `Config.Files` (PR 7, on `gioui.org/x/explorer`), `gioui.org/gpu/headless`, PR 7's registries, `PTQData`, the custom indicator routes (`/api/custom`).

**Spec:** overview decisions 23, 24, 28, 29, 33, 34, H4, H5, H6; desktop design "UI building blocks" (file dialogs), "Decisions to confirm" 6; measurements 2 (Take a snapshot, x 1207.3), 6.3 (the rail), 10 (the chart menu's "Object tree"), 12 (⌥D, ⌥⌘S), 32 (the object tree and data window, the Pine Editor's place, the drawer's keys), [A4] (the snapshot menu, Export chart data); stage 2's plan ("Hiding one drawing … with the object tree"); today's `panels.js` (`renderEditor`, the CSV export dialog, the import buttons), `ptq.js`.

> **Refreshed 2026-12-15** against `main` at `eb48466e` (stage 3 PRs 1 to 8, 10 and 11 merged) and PR 1's branch at `d2b39df5`. What changed:
>
> - Drawings are in three lists since stage 3 (the chart's own, the layout's, global), so hiding one goes through `editDrawings` and reaches the charts its list reaches. T47.
> - Hiding a study pushes no undo entry on `main`; the constraint says which of the tree's actions do.
> - The tree lists compares; the data window has a compare's value, follows a synced crosshair and stops at a replay's cut. T47, T48.
> - `customjs.Folder` has no watcher; T49 says what stands in for one, and how ⌘S stays the editor's.
> - The snapshot button's place is right of Settings, in the group PR 9 also needs; a snapshot of a grid is one image; the drawing to an image is the binary's. T50.
> - `eye.svg` and `eye-off.svg` exist.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-4-11-chart-tools`, cut from `main` once PR 10 has merged (track B).
- A hide, lock or remove from the tree is one `State.Update`, and an undo entry where the same from the chart is one: a drawing's through `editDrawings`, a study's removal through `removeIndicator`. Hiding a study, a compare or the volume pushes none today (`toggleIndicator`, `setCompareOpt`, `toggleVolume`), nor does removing a compare.
- The editor writes a file only on Save (⌘S in the editor) through `/api/custom` (the page) or `customjs`' folder (the desktop), and never while typing; a file changed on disk while unsaved edits exist asks before reloading.
- An image or CSV contains only the chart and its data: no key, path or account name.

## Review Focus

- **A drawing hidden from the tree on a symbol shown in two charts** (stage 3's sync modes). Expected: hidden wherever that drawing is drawn, as the drawing's `hidden` is one field in the list it is kept in: the layout's or the global one. A drawing that isn't synced is in its own chart's list and hides there alone. Task T47 `TestHidingASyncedDrawingHidesItEverywhere`.
- **The data window with the crosshair off the chart.** Expected: the last bar's values, as TradingView (measured, section 32.3). Task T48 `TestOffTheChartShowsTheLastBar`.
- **A 5,000-line custom indicator in the editor.** Expected: typing stays under a frame; colouring is per visible line. Task T46 `TestALongFileTypesFast`.
- **Copy image on a Linux without `wl-copy` or `xclip`.** Expected: the row is shown greyed with a hint naming them, as TradingView shows no copy when a browser can't. Task T50 `TestCopyImageWithoutAClipboardTool`.

---

### Task T46: `kit.Tree` and `kit.CodeEditor`

**Files:**
- Create: `internal/desktop/kit/tree.go`, `tree_test.go`, `codeedit.go`, `codeedit_test.go`, `jstokens.go`, `jstokens_test.go`
- Modify: `internal/desktop/kit/gallery.go`, `golden_cases_test.go`

**Interfaces:**
- Produces:

```go
type TreeRow struct{ ID string; Depth int; Icon func(gtx layout.Context, c color.NRGBA); Text, Hint string; Buttons []TreeButton; Selected, Dim bool }
type TreeButton struct{ ID string; Icon func(gtx layout.Context, c color.NRGBA); Tip string; On bool }
type TreeEvent struct{ Row, Button string; Kind string /* "select", "button", "menu" */ }
type Tree struct{ /* rows, list, hover */ }
func (t *Tree) Layout(gtx layout.Context, th *Theme, rows []TreeRow) layout.Dimensions
func (t *Tree) Events() []TreeEvent

type CodeEditor struct{ /* lines, cursor, selection, undo, find */ }
func (e *CodeEditor) SetText(s string)
func (e *CodeEditor) Text() string
func (e *CodeEditor) Changed() bool
func (e *CodeEditor) Layout(gtx layout.Context, th *Theme) layout.Dimensions
// tokens colours a line: keywords, strings, numbers, comments, as JavaScript's grammar has them.
func tokens(line string, inComment bool) ([]token, bool)
```

- [ ] **Step 1: Write the failing tests:** `TestTreeRowsAndIndent`; `TestTreeButtonsShowUnderThePointer`; `TestTreeKeyboard` (up, down, Delete fires the remove button's event); `TestCodeEditorTypesAndUndoes`; `TestCodeEditorTabIndentsTheSelection`; `TestCodeEditorFind` (⌘F); `TestTokensColourJavaScript` (a keyword, a template string, a regex, a block comment over two lines); `TestALongFileTypesFast` (5,000 lines: one keystroke's layout under 4 ms); `TestCopyAndPasteInTheEditor` (stage 1c's clipboard paths); goldens of both in the gallery, both themes.
- [ ] **Step 2: Run** `go test ./internal/desktop/kit/ -run 'Tree|CodeEditor|Tokens|LongFile|CopyAndPasteInThe'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/kit/...` and the golden job. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Kit: a tree list and a code editor"`

---

### Task T47: The object tree

**Files:**
- Create: `internal/desktop/shell/objecttree.go`, `objecttree_test.go`, `internal/desktop/icons/src/rail-objecttree.svg` (`eye.svg` and `eye-off.svg` are there)

**Interfaces:**
- Consumes: `addRailPage` (order 30, "Object tree and data window", two tabs), `addMenuRow` (`MenuChart` "Object tree", H4), `kit.Tree`, stage 2's drawing model (`hidden`, `locked`, remove, select), the studies' hide and remove.
- From stage 2's code: there are 17 drawing tools; a drawing may carry a `pane` key; the Hide and Lock modes exist (stage 2's PR 3; they are `Prefs.Draw`'s, shared by every tab); drawings sit under the candles unless selected or hovered. The chart's right-click menu already shows "Object tree", disabled (`internal/desktop/shell/chartmenu.go`); this task enables it.
- The tree is the active chart's (`s.cur()`) and each desktop tab has its own. `setDrawingHidden` runs within the slot and writes with `editDrawings`, which keeps a drawing in its list (the chart's own, the layout's or global, `drawscope.go`) and notes it for undo.
- The chart's compares have rows too (P: section 32 was read without one), with Hide and Remove through `setCompareOpt` and `removeCompare`.
- Produces: `type objectTreePage struct{ /* tab, tree */ }`, `func (s *Shell) setDrawingHidden(sl *slot, id string, hidden bool)`.

- [ ] **Step 1: Read** section 32's object tree rows into the test's table.
- [ ] **Step 2: Write the failing tests:** `TestTheRailHasTheObjectTreeThird`; `TestTheTreeListsPanesSeriesStudiesAndDrawings` (in section 32's order and depth); `TestTheTreeListsDrawingsUnderTheirPane` (a drawing with a `pane` key sits under that pane, one without under the main pane; from stage 2's code); `TestTheTreeListsOnlyThisSymbolsDrawings` (drawings are kept per symbol; a symbol change changes the list; from stage 2's code); `TestTheTreeFollowsHideAndLockModes` (stage 2's Hide and Lock modes show in the rows' eye and lock; from stage 2's code); `TestASelectedRowDrawsItsDrawingOverTheCandles` (as a drawing selected on the chart; from stage 2's code); `TestSelectingADrawingSelectsItOnTheChart`; `TestHidingOneDrawing` (one `Update`, `hidden: true`, the chart doesn't draw it, an undo entry); `TestHidingASyncedDrawingHidesItEverywhere`; `TestAChartsOwnDrawingHidesThereAlone`; `TestTheTreeListsCompares`; `TestLockAndRemoveFromTheTree` (rows 38 high; under the pointer a study shows Hide and Remove, the series Hide only, measured, section 32.3; a drawing's lock P); `TestHidingAStudy`; `TestTheChartMenusObjectTreeRowIsEnabledAndOpensIt` (stage 2's disabled row; from stage 2's code); `TestTheTreeFollowsTheActiveChart`; goldens: the tree with a series, two studies and three drawings, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'ObjectTreeThird|TreeLists|TreeFollowsHideAndLock|SelectedRowDraws|SelectingADrawing|HidingOneDrawing|HidingASynced|HidesThereAlone|LockAndRemoveFrom|HidingAStudy|ObjectTreeRowIsEnabled|TreeFollows'`. Expected: FAIL.
- [ ] **Step 4: Implement;** `go generate ./internal/desktop/icons`.
- [ ] **Step 5: Run** the package; draw the goldens in CI. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Object tree: the chart's panes, studies and drawings, with select, hide, lock and remove"`

---

### Task T48: The data window

**Files:**
- Create: `internal/desktop/shell/datawindow.go`, `datawindow_test.go`

**Interfaces:**
- Consumes: the object tree page's second tab, `Chart.ValuesAt`, the crosshair's bar, `addBinding` (⌥D opens the page on this tab, H5).
- It reads the active chart. While the pointer is on another chart of the layout, the active one's synced crosshair counts as its own. In replay the last bar is the one at the cut. A compare has its value after the symbol's.
- Produces: `type dataWindow struct{ /* rows */ }`.

- [ ] **Step 1: Write the failing tests:** `TestTheDataWindowsRows` (section 32's: the symbol's date, time, OHLC, change, volume, then each study's values by pane); `TestItFollowsTheCrosshair` (a pointer move changes the values; no chart body rebuilt); `TestOffTheChartShowsTheLastBar`; `TestItFollowsASyncedCrosshair`; `TestInReplayTheLastBarIsTheCuts`; `TestOptionDOpensIt`; goldens, both themes.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'DataWindows|FollowsTheCrosshair|ASyncedCrosshair|LastBarIsTheCuts|OffTheChart|OptionDOpens'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the package. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Data window: every value at the crosshair, and ⌥D"`

---

### Task T49: The indicator editor

**Files:**
- Create: `internal/desktop/shell/editor.go`, `editor_test.go`, `internal/desktop/icons/src/rail-editor.svg`
- Modify: `cmd/tradecraft-desktop/wiring.go` entries for the custom folder (a file of its own, `wire_custom.go`), `internal/webclient/custom.go` (list, read, save, delete over `/api/custom`), `internal/customjs/folder.go` (a way to tell that a file changed on disk)

**Interfaces:**
- Consumes: `addRailPage` (order 70, in the Pine Editor's place, `Overlay: true`: the overlay panel, measured, section 32.4), `kit.CodeEditor`, `Data.Indicators` and `Shell.IndicatorsChanged` (stage 1b), `Config.Custom` (PR 7; desktop: `customjs.Folder`, the server's own in this process, so that what is saved is registered; it has `List`, `Load`, `Save` and `Remove` and watches nothing: the files' times are looked at every 2 s while an editor is open (P), and a change loads the file and sends the `indicators` event as a save does; page: the routes and the `indicators` event).
- The editor is a tab's own. Its text field is in the shell's `FocusSet`: `readKeys` reads nothing while a field types, so ⌘S reaches the editor and not `savebutton.go`'s binding, and the editor reads ⌘S and ⌘F itself. A file open in two tabs is the disk's change for the second. Closing a tab with unsaved edits asks first (P), through `closequestion.go`.
- Produces: `type editorPage struct{ /* the file, the editor, errors */ }`.

- [ ] **Step 1: Write the failing tests:** `TestTheEditorListsCustomFiles`; `TestNewFromTheTemplate` (today's browser's starting file); `TestSaveWritesTheFileOnce`; `TestAnErrorPointsAtItsLine` (the server's compile error with its line: that line marked); `TestAddToChartAfterSave`; `TestADiskChangeWithoutEditsReloads`; `TestADiskChangeWithEditsAsks`; `TestDeleteAsksFirst`; `TestKeysInTheEditorStayInTheEditor` (a letter doesn't open symbol search; ⌘S saves the file, not the layout); goldens, both themes.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'EditorLists|NewFromTheTemplate|SaveWritesTheFile|ErrorPointsAt|AddToChartAfter|DiskChange|DeleteAsks|KeysInTheEditor'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the packages. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Indicator editor: custom indicators edited in the app, in the Pine Editor's place"`

---

### Task T50: Snapshots, Export chart data, Import bars, the PTQ tab, and the checks

**Files:**
- Create: `internal/desktop/shell/snapshot.go`, `snapshot_test.go`, `exportdata.go`, `exportdata_test.go`, `importbars.go`, `ptqtab.go`, `ptqtab_test.go`, `internal/desktop/clipimage/clip_darwin.go`, `clip_windows.go`, `clip_linux.go`, `clip_other.go`, `cmd/tradecraft-web/snapshot.go`, `internal/desktop/icons/src/camera.svg`, `golden_cases_tools_test.go`, `golden_tools_test.go` (the `golden` tag's half), `exit_tools_test.go`

**Interfaces:**
- Consumes: `addHeaderItem` (Take a snapshot, at order 10 in the group right of Settings that PR 9's T36 describes: section 2 has it there, at 1207.3, and `rightGroup` is left of Settings; whichever of the two merges first adds the group), `addBinding` (⌥⌘S; Copy chart image's key from section 32), `addMenuRow` (`MenuLayouts` "Export chart data…"; `MenuMain` "Import bars (CSV)…"), `addBottomTab` ("ptq", "PTQ", opened from its main-menu row), `PTQData`, `Config.Files`, the CSV options of today's export dialog, `Config.Imports.Bars` (PR 7).
- The chart area is every chart of the grid, or the maximized one (P). Only the tests use `gpu/headless` today (`internal/desktop/goldentest`): the shell records the charts' ops, and the binary draws them to an image, behind a `Config` field of this PR, so that the shell's imports stay as they are. A snapshot in replay shows the cut; Export chart data of the active chart stops at it (P).
- Produces: `func (s *Shell) snapshot() (image.Image, error)`, `type exportData struct{ /* dialog */ }`, `func (s *Shell) importBars()`, `type ptqTab struct{}`.

- [ ] **Step 1: Read** [A4]'s snapshot menu and Export chart data rows.
- [ ] **Step 2: Write the failing tests:** `TestTheSnapshotButton` (section 2's box and tooltip); `TestTheSnapshotMenu` (Download image, Copy image; [A4]'s keys); `TestDownloadWritesAPNG` (to a temp Downloads, the chart area's size at the window's scale, a toast naming the file); `TestAGridIsOneImage`; `TestExportStopsAtTheCut`; `TestCopyImage` (a fake clipboard got a PNG); `TestCopyImageWithoutAClipboardTool`; `TestExportChartDataIsTradingViewsCSV` ([A4]'s columns: time, OHLC, volume, each study's plots); `TestTodaysExportOptionsStay` (columns, separator, date pattern, decimals give today's file for the fixture); `TestImportBarsChartsTheFile` (a recorded Alpaca export: `CSV:NAME` opens); `TestThePTQTab` (status, what PTQ holds and has armed, the kill switch asks first, disarm; PTQ not running: today's text); `TestExitTools` (hide a drawing from the tree, read the data window, save a custom indicator and add it, download a snapshot, export data, import bars; reload on the same store: the same; today's browser version reads the drawing's `hidden` and the custom file).
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ ./internal/desktop/clipimage/ -run 'SnapshotButton|SnapshotMenu|DownloadWrites|AGridIsOne|StopsAtTheCut|CopyImage|ExportChartData|TodaysExportOptions|ImportBars|ThePTQTab|ExitTools'`. Expected: FAIL.
- [ ] **Step 4: Implement;** `go generate ./internal/desktop/icons`; draw the goldens in CI and look at each.
- [ ] **Step 5: Compare** the object tree, the data window, the editor's place and the snapshot menu with tradingview.com in both themes (section 32, [A4]); list what differs in the pull request.
- [ ] **Step 6: Commit** `git commit -m "Snapshots, Export chart data, Import bars and the PTQ tab, with golden images and exit checks"`

---

### Task T50a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)": the object tree, data window, editor, snapshots, export and import, PTQ)

- [ ] **Step 1: Write** each, with its keys, and that Copy image needs `wl-copy` or `xclip` on Linux.
- [ ] **Step 2: Check** each on a temp `-home` and `-port 0`.
- [ ] **Step 3: Commit** `git commit -m "README: object tree, data window, editor, snapshots and export"`

## Self-review notes

- **Checked in the code:** `/api/custom` (GET, POST, DELETE), `customjs`' folder; `/api/import/bars` and `/api/import/signal`; the browser's CSV export options in `panels.js`; stage 2's drawing fields `hidden` and `locked` (kept and honoured, per its overview).
- **Checked in the code (2026-12-15):** `drawings.go`, `drawscope.go`, `studies_edit.go`, `compare.go`, `customjs/folder.go`, `routes_custom.go`, `readKeys`, `savebutton.go`, `header.go`, `icons/src`, `goldentest`.
- Visual order and grouping in the tree stay in stage 7, group 8 (decision 23); the tree's rows have no drag.
