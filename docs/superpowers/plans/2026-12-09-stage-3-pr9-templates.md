# Stage 3, PR 9: Indicator, Drawing and Chart Templates Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Save and apply indicator templates from the Indicators chevron, drawing templates from a drawing's settings dialog, and chart templates from the Settings dialog's Template list; and give an indicator's Style tab the line width and line style that stage 2 left to this stage.

**Architecture:** The templates are state keys (PR 3): `indicatorTemplates` and `chartTemplates` by id, `drawingTemplates` by tool type. Each kind is one shell file with its menu or select, its save dialog (a kit dialog with one name field and, for indicators, two checkboxes), and its apply, each one `State.Update`. The indicator Style tab's two controls reuse stage 2's width and style menus and write `Indicator.Styles`; the chart draws a study's line with that width and dash.

**Tech Stack:** Go 1.27.1, the kit (`Dialog`, `TextField`, `Checkbox`, `Select`, `Menu`), stage 2's width and style menus (`kit.Palette.WidthPicked`, `DashPicked`), `chart/dash`.

**Spec:** overview decisions 12 and 25; parity design ("Named layouts, indicator templates, drawing templates", both surfaces, stage 3); stage 2 overview ("Drawing templates (the dialog's Template select) → stage 3"; "Width and style on an indicator's Style tab → stage 3"); measurements [A] (each template's menu, dialog and apply), [L] (the chevron for a visitor), 2 (the chevron at 442.6, 24 × 38), 8.3 (indicator settings), 23.5 (the Settings dialog's Template select: `Apply defaults`, `Save as…`), 25.5 (a drawing's settings dialog).

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-3-9-templates`, cut from `main` once PR 8 has merged (track B).
- Saving a template is one `State.Update`; applying one is one `State.Update` on what it changes and one undo entry where stage 2's stack covers it (a drawing's style).
- A template a build doesn't fully understand (an unknown indicator id, a style key it doesn't know) is applied as far as it is understood and the rest is kept in the template as it was.
- Template names are the user's text: any Unicode, trimmed, at most 64 characters (P), shown as typed.

## Review Focus

- **A template with an indicator this build doesn't have** (a custom indicator since deleted). Expected: applying adds the others; the missing one is added as an unknown indicator kept in the pane (the browser skips such ids already) and a toast in our words names it. Task L33 `TestATemplateWithAMissingIndicator`.
- **Two templates of the same name.** Expected: saving under a name that exists asks to replace it, as [A] has it (P: the dialog says the name is taken, Ok replaces). Task L33 `TestSavingUnderATakenName`, Task L34 `TestADrawingTemplateNameIsPerTool`.
- **Applying a chart template while the Settings dialog previews.** Expected: the dialog shows the template's values as a preview; Cancel restores what was there, as Apply defaults does (23.6). Task L35 `TestCancelUndoesAnAppliedTemplate`.

---

### Task L33: Indicator templates

**Files:**
- Create: `internal/desktop/shell/indtemplates.go`, `indtemplates_test.go`, `internal/desktop/icons/src/chevron-templates.svg` if [L]'s chevron differs from the interval menu's
- Modify: nothing outside the new files but the header's registration

**Interfaces:**
- Consumes: `addHeaderItem` (`afterIndicators`, right after the Indicators button), `state.IndicatorTemplate`, `layouts.Edit` on the active pane, `newUID`, `kit.Menu`, `kit.Dialog`.
- Produces:

```go
func (s *Shell) saveIndicatorTemplate(name string, rememberSymbol, rememberInterval bool)
func (s *Shell) applyIndicatorTemplate(id string)
func (s *Shell) deleteIndicatorTemplate(id string)
func (s *Shell) renameIndicatorTemplate(id, name string)
```

Applying (P until [A]): the active chart's indicators are replaced by the template's, each with a new `uid` and its `params`, `tf`, `hidden`, `colors` and `styles`; `source` references between them are rewritten to the new uids; the symbol and interval are set when the template has them. The menu: "Save indicator template…", a line, the templates by name with a delete and a rename button on hover ([A]).

- [ ] **Step 1: Read [A]'s and [L]'s chevron, dialog and apply rows.**
- [ ] **Step 2: Write the failing tests:** `TestTheChevronIsAfterIndicators`; `TestSaveAnIndicatorTemplate` (one `Update`; the template has the chart's indicators, and a `source` that names another indicator of the chart names that indicator's entry in the template); `TestRememberSymbolAndInterval`; `TestApplyReplacesTheIndicators`; `TestApplyRewritesSources` (an RSI on an EMA keeps its source after applying); `TestApplySetsSymbolAndInterval`; `TestATemplateWithAMissingIndicator`; `TestSavingUnderATakenName`; `TestDeleteAndRename`; goldens of the menu and the dialog, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'Chevron|IndicatorTemplate|Remember|ApplyReplaces|ApplyRewrites|ApplySets|MissingIndicator|TakenName|DeleteAndRename'`. Expected: FAIL.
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
func (s *Shell) saveDrawingTemplate(id, name string)  // the drawing's colour and style under its tool type
func (s *Shell) applyDrawingTemplate(drawingID, tool string, index int)
func (s *Shell) applyDrawingDefault(drawingID string) // "Apply default": removes color and style, so TradingView's defaults show
```

Applying writes the template's `color` and `style` over the drawing's, keeps its points, text and anything else, and is one undo entry ("apply template", P). In the dialog it previews through `Chart.Override` until Ok, and Cancel drops it, as the dialog's other rows do. Decision 4 of stage 2 still holds: a drawing the app wrote keeps a `color`.

- [ ] **Step 1: Read [A]'s drawing template rows.**
- [ ] **Step 2: Write the failing tests:** `TestTheDialogHasATemplateSelect` (Save as…, Apply default, the tool's saved names); `TestSaveADrawingTemplate` (`drawingTemplates.trend` gains one with the drawing's colour and style); `TestApplyADrawingTemplatePreviewsThenOk` (one `Update` at Ok, one undo entry); `TestCancelDropsTheTemplate`; `TestApplyDefault`; `TestADrawingTemplateNameIsPerTool` (a Trendline template isn't offered on a Rectangle); `TestATemplatesUnknownStyleKeysAreKept`; goldens of the dialog's foot with the select open, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'TemplateSelect|DrawingTemplate|ApplyADrawing|CancelDrops|ApplyDefault|PerTool|UnknownStyleKeys'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the package. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Shell: drawing templates in a drawing's settings dialog"`

---

### Task L35: Chart templates

**Files:**
- Create: `internal/desktop/shell/charttemplates.go`, `charttemplates_test.go`
- Modify: `internal/desktop/shell/settings.go` (the Template select gets `Save as…` and the saved names under `Apply defaults`)

**Interfaces:**
- Consumes: the Settings dialog's draft and preview (`chartSettings.draft.preview`), `state.ChartTemplate`, `settings.look`.
- Produces: `func (s *Shell) saveChartTemplate(name string)`; `func (s *Shell) applyChartTemplate(id string)` (into the dialog's draft, as Apply defaults does).

A chart template is a copy of `settings.look` (and, as later stages type more of the dialog, of those keys); applying fills the dialog's draft with it, the chart previews it, Ok keeps it, Cancel restores (23.6). It applies to every chart of the window (decision 25).

- [ ] **Step 1: Read [A]'s chart template rows.**
- [ ] **Step 2: Write the failing tests:** `TestTheTemplateSelectHasSaveAs`; `TestSaveAChartTemplate` (the look as it is in the dialog); `TestApplyAChartTemplatePreviews`; `TestCancelUndoesAnAppliedTemplate`; `TestOkKeepsItForEveryChart` (four charts: each shows the template's grid lines); `TestATemplatesUnknownLookKeysAreWritten` (a key of today's browser version, `look.up`, goes into `settings.look` as it was).
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'SelectHasSaveAs|ChartTemplate|CancelUndoes|OkKeeps|UnknownLookKeys'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the package. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Shell: chart templates in the Settings dialog"`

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
- [ ] **Step 6: Compare** the chevron's menu, the three dialogs and the Style tab with tradingview.com in both themes ([A]); list what differs in the pull request.
- [ ] **Step 7: Commit** `git commit -m "Indicators: a line's width and style on the Style tab"`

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
