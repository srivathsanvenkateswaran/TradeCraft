# Stage 3, PR 9: Indicator, Drawing and Chart Templates Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Save and apply indicator templates from the Indicators chevron, put an indicator or a chart's indicators on every chart of the layout, save and apply drawing templates from a drawing's settings dialog, give each chart its own settings with the dialog's Apply to all, save and apply chart templates; and give an indicator's Style tab the line width and line style that stage 2 left to this stage.

**Architecture:** The templates are state keys (PR 3): `indicatorTemplates` and `chartTemplates` by id, `drawingTemplates` by tool type. Each kind is one shell file with its menu or select, its save dialog (a kit dialog with one name field and, for indicators, two checkboxes), and its apply, each one `State.Update`. The indicator Style tab's two controls reuse stage 2's width and style menus and write `Indicator.Styles`; the chart draws a study's line with that width and dash.

**Tech Stack:** Go 1.27.1, the kit (`Dialog`, `TextField`, `Checkbox`, `Select`, `Menu`), stage 2's width and style menus (`kit.Palette.WidthPicked`, `DashPicked`), `chart/dash`.

**Spec:** overview decision 12, H4, H7 and H8 ("Layouts, charts, drawings, indicators, and their interaction"; "Indicator templates with a saved symbol"); parity design ("Named layouts, indicator templates, drawing templates", both surfaces, stage 3); stage 2 overview ("Drawing templates (the dialog's Template select) → stage 3"; "Width and style on an indicator's Style tab → stage 3"); measurements [A] (each template's menu, dialog and apply), section 31 (the chevron for a visitor), 2 (the chevron at 442.6, 24 × 38), 8.3 (indicator settings), 23.5 (the Settings dialog's Template select: `Apply defaults`, `Save as…`), 25.5 (a drawing's settings dialog).

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-3-9-templates`, cut from `main` once PR 8 has merged (track A).
- Saving a template is one `State.Update`; applying one is one `State.Update` on what it changes and one undo entry where stage 2's stack covers it (a drawing's style; from stage 2's code, also indicators removed with their panes' drawings, `undoEntry.Indicators` and `Others`).
- A template a build doesn't fully understand (an unknown indicator id, a style key it doesn't know) is applied as far as it is understood and the rest is kept in the template as it was.
- Template names are the user's text: any Unicode, trimmed, at most 64 characters (P), shown as typed.

## Review Focus

- **A template with an indicator this build doesn't have** (a custom indicator since deleted). Expected: applying adds the others; the missing one is added as an unknown indicator kept in the pane (the browser skips such ids already) and a toast in our words names it. Task L33 `TestATemplateWithAMissingIndicator`.
- **Two templates of the same name.** Expected: saving under a name that exists asks to replace it, as [A] has it (P: the dialog says the name is taken, Ok replaces). Task L33 `TestSavingUnderATakenName`, Task L34 `TestADrawingTemplateNameIsPerTool`.
- **Applying a chart template while the Settings dialog previews.** Expected: the dialog shows the template's values as a preview; Cancel restores what was there, as Apply defaults does (23.6). Task L35 `TestCancelUndoesAnAppliedTemplate`.

---

### Task L33: Indicator templates, and indicators to the entire layout

**Files:**
- Create: `internal/desktop/shell/indtemplates.go`, `indtemplates_test.go`, `internal/desktop/icons/src/chevron-templates.svg` if section 31.8's chevron differs from the interval menu's
- Modify: `internal/desktop/shell/studies_edit.go` (the legend's indicator menu gains "Add this indicator to the entire layout"), stage 2's `chartmenu.go` (the chart's menu gains "Apply these indicators to the entire layout")

**Interfaces:**
- Consumes: `addHeaderItem` (`afterIndicators`, right after the Indicators button), `state.IndicatorTemplate`, `layouts.Edit` on the active pane, `newUID`, `kit.Menu`, `kit.Dialog`.
- Produces:

```go
func (s *Shell) saveIndicatorTemplate(name string, rememberSymbol, rememberInterval bool)
func (s *Shell) applyIndicatorTemplate(id string)
func (s *Shell) deleteIndicatorTemplate(id string)
func (s *Shell) renameIndicatorTemplate(id, name string)
// addIndicatorToLayout adds a copy of one indicator (a new uid each) to every other chart of the layout;
// applyIndicatorsToLayout puts the active chart's indicators on every other chart, replacing theirs (H7).
// One update each.
func (s *Shell) addIndicatorToLayout(uid string)
func (s *Shell) applyIndicatorsToLayout()
```

Applying (H8): the active chart's indicators and indicator panes are replaced by the template's, each with a new `uid` and its `params`, `tf`, `hidden`, `colors` and `styles`; `source` references between them are rewritten to the new uids; the interval is set when the template remembers it, and the symbol when its "Remember symbol" was ticked (H8). From stage 2's code, removing an indicator removes the drawings in its pane (their `pane` key is its uid) in the same update and undo entry; so applying a template, and Apply these indicators to the entire layout on the other charts, removes the replaced indicators' pane drawings, from every list L54 keeps them in, in the template's one update, and the apply is one undo entry that brings indicators and drawings back. The new uids mean no drawing left elsewhere attaches to a new pane. The replaced panes' heights stay in the chart's memory by their old uids, and the new panes get the default share. A template saves no drawings and no heights. The menu: "Save indicator template…", a line, the templates by name with a delete and a rename button on hover ([A]).

- [ ] **Step 1: Read [A]'s and section 31.8's chevron, dialog and apply rows.**
- [ ] **Step 2: Write the failing tests:** `TestTheChevronIsAfterIndicators`; `TestSaveAnIndicatorTemplate` (one `Update`; the template has the chart's indicators, and a `source` that names another indicator of the chart names that indicator's entry in the template); `TestRememberSymbolAndInterval`; `TestApplyReplacesTheIndicators`; `TestApplyRewritesSources` (an RSI on an EMA keeps its source after applying); `TestApplySetsSymbolAndInterval`; `TestATemplateWithAMissingIndicator`; `TestSavingUnderATakenName`; `TestDeleteAndRename`; `TestAddThisIndicatorToTheEntireLayout` (four charts: three get an EMA with their own uid, one `Update`); `TestApplyTheseIndicatorsToTheEntireLayout` (the others' indicators replaced); `TestApplyingATemplateRemovesThePanesDrawings` (an RSI with a Trendline in its pane: after applying, the drawing is gone from the state in the same `Update`; from stage 2's code); `TestUndoOfAnAppliedTemplateBringsBackIndicatorsAndDrawings` (one `⌘Z`); `TestApplyingToTheEntireLayoutRemovesTheirPanesDrawings`; goldens of the menu, the dialog and the two menu rows, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'Chevron|IndicatorTemplate|Remember|ApplyReplaces|ApplyRewrites|ApplySets|MissingIndicator|TakenName|DeleteAndRename|PanesDrawings|AnAppliedTemplate'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the package; draw the goldens in CI. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Shell: indicator templates from the Indicators chevron"`

---

### Task L34: Drawing templates

**Files:**
- Create: `internal/desktop/shell/drawtemplates.go`, `drawtemplates_test.go`
- Modify: `internal/desktop/shell/drawsettings.go` (stage 2's dialog gets the Template select in its foot, at the left, as 23.5's), `drawtoolbar.go` if [A] finds a template button on the floating toolbar

**Interfaces:**
- Consumes: `openDrawSettings`, `editDrawings`, `state.DrawingTemplate`, the drawing's `Color` and `Style`, `Chart.Override` (the dialog previews).
- Produces:

```go
func (s *Shell) saveDrawingTemplate(id, name string)  // the drawing's colour and style under its tool type, with a new template id
func (s *Shell) applyDrawingTemplate(drawingID, templateID string) // by id, so a template deleted elsewhere can't shift it
func (s *Shell) applyDrawingDefault(drawingID string) // "Apply default": removes color and style, so TradingView's defaults show
```

Applying writes the template's `color` and `style` over the drawing's, keeps its points, text and anything else (from stage 2's code, its `pane` too, so a drawing in an indicator's pane stays there), and is one undo entry ("apply template", P). In the dialog it previews through `Chart.Override` until Ok, and Cancel drops it, as the dialog's other rows do. Decision 4 of stage 2 still holds: a drawing the app wrote keeps a `color`.

- [ ] **Step 1: Read [A]'s drawing template rows.**
- [ ] **Step 2: Write the failing tests:** `TestTheDialogHasATemplateSelect` (Save as…, Apply default, the tool's saved names); `TestSaveADrawingTemplate` (`drawingTemplates.trend` gains one with the drawing's colour and style); `TestApplyADrawingTemplatePreviewsThenOk` (one `Update` at Ok, one undo entry); `TestCancelDropsTheTemplate`; `TestApplyDefault`; `TestADrawingTemplateNameIsPerTool` (a Trendline template isn't offered on a Rectangle); `TestATemplatesUnknownStyleKeysAreKept`; `TestATemplateDeletedElsewhereIsntApplied` (another surface deletes the first of two templates: applying the second by id applies the second); `TestADrawingTemplateKeepsThePane` (a Trendline in an RSI's pane keeps `pane`; the template saved from it has no `pane`; from stage 2's code); goldens of the dialog's foot with the select open, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'TemplateSelect|DrawingTemplate|ApplyADrawing|CancelDrops|ApplyDefault|PerTool|UnknownStyleKeys|KeepsThePane'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the package. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Shell: drawing templates in a drawing's settings dialog"`

---

### Task L35: Per-chart settings, Apply to all, and chart templates

**Files:**
- Create: `internal/desktop/shell/charttemplates.go`, `charttemplates_test.go`
- Modify: `internal/desktop/shell/settings.go` (the dialog edits the active chart's look; its foot gets Apply to all where [A] puts it; the Template select gets `Save as…` and the saved names under `Apply defaults`), `view.go`'s `applyLook` (per slot, from `slotView.Look`) and `newState` (a state with `layouts` has charts), `bottombar.go`'s `setUTC` (the active chart's zone; from stage 2's code)

**Interfaces:**
- Consumes: the Settings dialog's draft and preview (`chartSettings.draft.preview`), `state.ChartTemplate`, `settings.look`.
- Produces: `func (s *Shell) saveChartTemplate(name string)`; `func (s *Shell) applyChartTemplate(id string)` (into the dialog's draft, as Apply defaults does); `func (s *Shell) applyLookToAll()` (Apply to all: the active chart's look into every pane of the layout, one update).

Chart settings are per chart (H4): the dialog shows and writes the active chart's `panes[i].look`, holding only what differs from `settings.look`, which stays the default for charts without their own and what today's browser version reads. Apply to all copies the active chart's look to every chart of the layout. A chart template is a copy of a chart's look; applying it fills the dialog's draft, the active chart previews it, Ok keeps it, Cancel restores (23.6). The time zone (Symbol › Timezone) is one of the chart's settings (overview H4): the dialog and the bottom bar's clock menu write the active chart's `look.utc` when it differs from `settings.utc`, Apply to all copies it, and a chart template carries it (P until [A]). From stage 2's code, `settings.utc` stays the default and what today's browser reads: a new install starts in UTC; a state with charts but no saved zone keeps local time and writes `settings.utc` at its first change; `newState` counts a state with `layouts` as one with charts.

- [ ] **Step 1: Read [A]'s chart template and Apply to all rows.**
- [ ] **Step 2: Write the failing tests:** `TestTheTemplateSelectHasSaveAs`; `TestSaveAChartTemplate` (the look as it is in the dialog); `TestApplyAChartTemplatePreviews`; `TestCancelUndoesAnAppliedTemplate`; `TestTheDialogEditsTheActiveChart` (four charts: only the active one's `look` is written, the others unchanged); `TestApplyToAll` (every pane's look, one `Update`); `TestAChartWithoutItsOwnLookShowsTheDefault`; `TestTheBrowsersLookIsTheDefault` (`settings.look` untouched by a per-chart edit); `TestATemplatesUnknownLookKeysAreWritten` (a key of today's browser version, `look.up`, goes into `settings.look` as it was); `TestEachChartHasItsZone` (two charts, UTC picked on the active one: its `look.utc` is written, the other shows `settings.utc`'s zone; from stage 2's code); `TestApplyToAllCopiesTheZone`; `TestAChartTemplateCarriesTheZone`; `TestANewInstallStartsInUTC` and `TestALayoutsStateWithoutAZoneKeepsLocalTime` (from stage 2's code).
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'SelectHasSaveAs|ChartTemplate|CancelUndoes|EditsTheActiveChart|ApplyToAll|WithoutItsOwnLook|BrowsersLook|UnknownLookKeys|ItsZone|CopiesTheZone|CarriesTheZone|StartsInUTC|KeepsLocalTime'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the package. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Shell: settings per chart with Apply to all, and chart templates"`

---

### Task L36: An indicator line's width and style

**Files:**
- Modify: `internal/desktop/shell/indsettings.go` (the Style tab's line rows gain a width and a style button), `studies_conv.go` (a series' width and dash from `Indicator.Styles`), `internal/desktop/chart/study.go` (`Series.Dash`), `render_study.go` (a dashed or dotted line through `dash.Dashed` and `dash.Dotted`)

**Interfaces:**
- Consumes: stage 2's width and style menus (`kit.Palette.WidthPicked`, `DashPicked`), `dash.Dashed`, `dash.Dotted`, `state.LineStyle`.
- Produces: `chart.Series.Dash dash.Pattern` (none for solid).

- [ ] **Step 1: Read [A]'s Style tab row** (the controls' place beside the colour button, their menus).
- [ ] **Step 2: Write the failing tests:** chart: `TestADashedStudyLine`, `TestAStudyLinesWidth`; shell: `TestTheStyleTabHasWidthAndStyle`, `TestWidthIsWritten` (one `Update` at Ok, `styles.<output>.width`), `TestCancelKeepsTheOldStyle`, `TestATemplateKeepsTheStyles` (L33's template carries them); goldens of the Style tab, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/chart/ ./internal/desktop/shell/ -run 'DashedStudy|StudyLinesWidth|StyleTabHas|WidthIsWritten|CancelKeepsTheOld|TemplateKeepsTheStyles'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** both packages; draw the goldens in CI. Expected: PASS.
- [ ] **Step 6: Write** `exit_templates_test.go`'s `TestExitTemplates`: save an indicator template with symbol and interval and apply it on another chart; add an indicator to the entire layout; save a Trendline template and apply it to another Trendline; change the active chart's settings, Apply to all, save a chart template and apply it on another layout; reopen the shell on the same store after each: what was saved is there.
- [ ] **Step 7: Compare** the chevron's menu, the menus' rows, the three dialogs, Apply to all and the Style tab with tradingview.com in both themes ([A]); list what differs in the pull request.
- [ ] **Step 8: Commit** `git commit -m "Indicators: a line's width and style on the Style tab"`

---

### Task L36a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)", the page's section)

- [ ] **Step 1: Write** where each kind of template is saved and applied, and the Style tab's width and style.
- [ ] **Step 2: Check** each on a temp `-home` and `-port 0`.
- [ ] **Step 3: Commit** `git commit -m "README: templates"`

## Self-review notes

- **Checked in the code:** `chart.Series` has `Width` and no dash; the Settings dialog's foot has a Template select with `Apply defaults` (`settings.go`, 23.9 left `Save as…` out for want of templates); stage 2's plan puts the drawing dialog in `drawsettings.go` without a Template select (its decision 13).
- **Left open on purpose:** what applying an indicator template does to the chart's other indicators, and the menus' look ([A]).
