# Stage 2, PR 9: Text, Note and Text on a Drawing Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Type on the chart: the Text tool, the Note tool with its leader line, and a label on a line or a rectangle through the "Add text" hint.

**Architecture:** The text box on the chart is a kit text field without a line or a fill, laid out by the shell over the chart where the chart says the text goes. Because it is a real text field, the window's `FocusSet` keeps every shortcut away while it is open. A new Text or Note is written once, with its text, when the box closes. `drawings/text.go` builds the label of every tool that has a text, so that a line's text and a Note's are the same code.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3` (`widget.Editor` in its multi-line form), the kit.

**Spec:** measurements 25.1 ("Text on a line"), 25.2, 25.4 (rows Text and Note, and the paragraph under the table about the text box), 25.5 (the dialog's text field); drawing-tools spec 1.10, gap 12; design "Drawing schema v2" ("Text"). Overview: `2026-12-08-stage-2-overview.md`.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-2-9-text`, cut from `app/stage-2-8-positions`: track B's last.
- No `prompt()`-like dialog: text is typed where it will stand.
- While the box is open, no chart or tool shortcut fires and `⌫` deletes a letter (25.4). Esc leaves the box first.
- A Text the browser made (a `color`, no `style.textColor`) is drawn as the browser draws it, white 13 px text on a box in `color`. A Text the app makes writes `style.textColor` and `color` (overview, decision 19).
- The kit's text field must still pass stage 1c's typing gate (Task W5) in its new form; that check is in PR 11, and this PR changes nothing in how the one-line field handles keys.
- The box's caret is the only thing in stage 2 that asks for timed frames, and only while the box is open.

## Review Focus

- **Text nobody could have typed with a `prompt()`:** 5,000 characters, forty lines, an emoji, right-to-left letters, a tab. Expected: it is saved as typed, drawn clipped to the pane, and the browser shows what its one `fillText` makes of it without breaking. Task D55 `TestALongTextIsClippedAndKept`.
- **The box open when something else happens:** the symbol changes, the window loses the keyboard, the drawing's bars scroll out of view, undo is pressed. Expected: the text typed so far is kept (written, for a drawing that exists; the drawing created, for a new one with text), and the box closes. Task D54 `TestTheBoxEndsWhenTheSymbolChanges`.
- **An empty text.** Expected: a new Text or Note whose box is left empty isn't created (measured, section 30.5: TradingView removes it when it is deselected); clearing an existing one's text removes the `text` key and keeps the drawing, which then shows its placeholder only while selected. Task D55 `TestAnEmptyNewTextIsNothing`.

---

### Task D54: A text field of several lines, and the text box on the chart

**Files:**
- Modify: `internal/desktop/kit/textfield.go`, `textfield_test.go`, `internal/desktop/chart/draw_input.go` (emits `DrawText`)
- Create: `internal/desktop/shell/drawtext.go`, `drawtext_test.go`

**Interfaces:**
- Consumes: `kit.TextField` (`Bare`), `kit.FocusSet`, `DrawText` and `DrawingEvent.Rect` (Task D13), `Chart.Override`, `Shell.editDrawings`.
- Produces:

```go
// TextField gains:
//   Lines bool             // Enter starts a new line; the field is as high as its text. Submitted never fires
//   Color color.NRGBA      // the text's colour when not zero
//   TextSize unit.Sp       // the text's size when not zero
// DrawingEvent gains Pending: the drawing has no saved form yet (a Text or Note just placed).

// textBox is the open box. There is at most one.
type textBox struct{ /* the drawing's id, whether it is new, the field, where it is */ }
func (s *Shell) openTextBox(e chart.DrawingEvent)
func (s *Shell) closeTextBox(keep bool) // writes when keep and the text changed
```

Measured (25.4): the box is a text area over the chart, 14 px, with no fill and no border, in the text's colour; empty, it shows "Add text" at half opacity and a caret of 2 × 14. A click elsewhere ends the typing, and for a Text also the selection. Esc leaves the box and the selection. With a Text selected, a click on it opens the box again, and so does a double click.

How the box and the drawing meet: the chart emits `DrawText` with the place and size of the text's label; the shell lays the field out there, focused. While it is open the chart draws the drawing without its text (through `Chart.Override`), so the text isn't seen twice. Closing with `keep` writes once. For a pending drawing with text it pushes two undo entries, as TradingView's stack has them (measured, section 30.6): `create <name>` (the drawing without its text) and `change <name> text` (`change text text` for a Text), through `editSteps` (Task D18b), so the first `⌘Z` takes the text away and the second the drawing. For an existing one whose text changed it pushes `change <name> text`, nothing when it didn't. A click elsewhere, a change of symbol, interval or type, and the window losing the keyboard close with `keep`; Esc closes with `keep` too (measured, section 30.5: the Text stays with its text, selected). Esc on an empty new box closes it and leaves the pending Text on the chart, selected, with its placeholder and unwritten; the next deselection drops it (measured, section 30.5: TradingView removes it then, as its own undo entry, which the app needn't push since nothing was written).

- [ ] **Step 1: Write the failing tests:** kit: `TestLinesFieldGrows` (Enter adds a line and the field's height is two lines; `Submitted` stays false); `TestLinesFieldArrows` (Up and Down move between lines); `TestOneLineFieldIsAsBefore` (stage 1b's tests of Enter and the arrows pass unchanged); `TestFieldColourAndSize`. Shell, with a test tool that has a text: `TestTheBoxOpensWhereTheChartSays`; `TestTypingInTheBoxFiresNoShortcut` (`T`, `⌥T`, `⌫` and `1`: the text changes, no tool is armed, symbol search and the interval box stay closed, the drawing stays); `TestAClickElsewhereKeepsTheText` (one `Update`, the drawing's `text` is what was typed); `TestEscLeavesTheBox` (the typed text is written and the drawing stays selected); `TestEscOnAnEmptyNewBox` (no `Update`; the placeholder stays while selected; a click elsewhere drops it, still with no `Update`); `TestAnUnchangedTextWritesNothing`; `TestTheBoxEndsWhenTheSymbolChanges` (the text is written to the drawing's own symbol); `TestTheDrawingIsntDrawnTwice` (while the box is open the layer has no label for that drawing); `TestTheCaretIsTheOnlyTimedFrame` (with the box open the window asks for the caret's blink; closed, for nothing).
- [ ] **Step 2: Run** `go test ./internal/desktop/kit/ ./internal/desktop/shell/ -run 'LinesField|OneLineField|FieldColour|TheBox|TypingInTheBox|AClickElsewhere|EscLeaves|EscOnAnEmpty|AnUnchangedText|TheDrawingIsnt|TheCaret'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** both packages and `GOOS=js GOARCH=wasm go vet ./internal/desktop/kit/ ./internal/desktop/shell/`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Type on the chart: a borderless text box over a drawing's text"`

---

### Task D55: Text

**Files:**
- Create: `internal/desktop/drawings/text.go`, `tool_text.go`, and their `_test.go`
- Modify: `internal/desktop/chart/draw_input.go` (a one-click tool whose behaviour asks for text emits `DrawText` in place of `DrawCreated`), the fixture

**Interfaces:**
- Consumes: `Register`, `Label`, `Style.BrowserText`, `Behaviour`.
- Produces: the registered `text`; `Behaviour.Text bool` (the tool's last click opens the text box); `func textLabel(d *Drawing, at Pt, st Style) Label`.

Measured (25.4, 25.2):

| Part | Measure |
|---|---|
| Click | one. It opens the text box at once; the cursor's button is already active again |
| Text | #2962ff, 14 px, left-aligned, starting 2.5 dp right of the point's bar, with its first line's middle 10 dp below the point |
| Handles | none drawn |
| Axes | selected: a mark on the point's price and bar |
| Toolbar | Text color #2962ff, Font size (14). "Anchor drawing" isn't built (measured, section 30.5: it pins the text to the screen; it needs a screen place in the schema) |
| Dialog | **Text**: colour, size 14, the text in the large field (334 × 166). Background, Border and Text wrap aren't built. No Style or Coordinates tab |

The label is the body. A browser-made Text (`BrowserText`) is drawn as `drawings.js` draws it: 13 px white text 5 dp inside a box 18 dp high in `color`, from the point to the right, its middle on the point. Lines after the first are drawn below it at the font's line height.

What the app writes: `{"id": …, "type": "text", "points": [{time, price}], "text": "…", "color": "#2962ff", "style": {"textColor": "#2962ff"}}`. A change of the text colour writes both keys.

- [ ] **Step 1: Write the failing tests:** `TestTextScene` (one body label at 2.5 dp right and 10 dp below the point, `H` at the start, size 14, the text colour, no box); `TestABrowserTextKeepsItsBox` (a box in `color`, white 13 px text, the box's middle on the point); `TestTextOfSeveralLines`; `TestALongTextIsClippedAndKept` (5,000 characters with a tab and an emoji: `Raw` marshals to the input, and the label's rectangle, as the chart fills it in, is cut at the pane's edge); `TestTextHasNoHandles`; `TestTextMarks`; `TestTextToolbarAndSettings`; `TestTextColourWritesBothKeys`; chart: `TestPlacingATextAsksForItsBox` (one press: a `DrawText` with `Pending`, no `DrawCreated`, and `ToolDone`); `TestAClickOnASelectedTextOpensItsBox`; shell: `TestTypingANewText` (`armTool("text")`, a press, type "hi", click elsewhere: one `Update` with the fixture's shape and two undo entries, `create text` and `change text text`; `⌘Z` once leaves the Text without its text, twice removes it: section 30.6); `TestAnEmptyNewTextIsNothing` (no update, no entry); `TestClearingATextKeepsTheDrawing`; `TestTextFixture`.
- [ ] **Step 2: Run** `go test ./internal/desktop/drawings/ ./internal/desktop/chart/ ./internal/desktop/shell/ -run 'Text'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the three packages, the state's, and the node test. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Add the Text tool, typed straight onto the chart"`

---

### Task D56: Note

**Files:**
- Modify: `internal/desktop/drawings/tool_text.go`, `tool_text_test.go`, the fixture

**Interfaces:**
- Consumes: `textLabel`, `Dot`, `Look.Dark`, `Behaviour.Text`.
- Produces: the registered `note`.

Measured (25.4, 25.2), dark / light:

| Part | Measure |
|---|---|
| Clicks | 2: the first is the place the note is about, the second where its label sits. The text box opens after the second |
| Line | 1 px between the two points, #dbdbdb / #000 |
| Dot | radius 2 on the first point in the line's colour, ringed in the pane's colour |
| Label | a box 26 dp high, radius 4, #222222 / #fff, with the second point on the middle of its left side; the text 8 dp in, 14 px, #dbdbdb / #000; the box 8 dp wider than the text on each side |
| Handles | two round ones: on the point and on the label's left side |
| Toolbar | Line tool colors, Line tool backgrounds, Line tool text colors |
| Dialog | **Style**: Label background (check and colour), Line color. **Text**: colour, size 14, the text. **Coordinates**: #1, #2. Label border isn't built |

The line and the label are the body. The colours a new Note gets are those of the theme it is made in, written out (overview, decision 4), so a note made in the dark theme keeps its light text on a dark label when the theme changes, as a drawing with chosen colours does.

`note` is a new type: the browser skips it and keeps it.

What the app writes, in the dark theme: `{"id": …, "type": "note", "points": [two], "text": "…", "color": "#dbdbdb", "style": {"fill": "#222222", "textColor": "#dbdbdb"}}`.

- [ ] **Step 1: Write the failing tests:** `TestNoteScene` (one body line of width 1, a dot of radius 2 with its ring, one body label with `Box`, `Radius` 4, `PadX` 8, 26 dp high, its left side's middle on the second point); `TestNoteDefaultsFollowTheTheme` (the three colours for `Look.Dark` and for light, at creation); `TestASavedNoteKeepsItsColours` (the dark note's JSON built with `Look.Dark` false has the same colours); `TestNoteHandles`; `TestNoteToolbarAndSettings`; `TestPlacingANoteOpensItsBoxAfterTheSecondClick` (chart: two presses, then `DrawText` with `Pending`); `TestAnEmptyNewNoteIsNothing`; `TestNoteFixture`.
- [ ] **Step 2: Run** `go test ./internal/desktop/drawings/ ./internal/desktop/chart/ ./internal/desktop/shell/ -run Note`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the packages and the node test (a `note` isn't drawn and can't be hit there). Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Add the Note tool: a label with a thin line to the spot it is about"`

---

### Task D57: Text on lines and rectangles

**Files:**
- Modify: `internal/desktop/drawings/text.go`, `tool_lines.go`, `tool_boxes.go`, `tool_levels.go`, `scene.go` (`Label.Hint`), their tests; `internal/desktop/chart/draw_input.go`, `draw_select_test.go`

**Interfaces:**
- Consumes: `Label.Angle`, `Look.Selected`, `Look.Hover`, `ShapeText`, `DrawText`.
- Produces: `Label.Hint bool` (the "Add text" hint: a press on it emits `DrawText`); `func lineText(d *Drawing, a, b Pt, st Style, lk Look, out *Scene)`.

Measured (25.1): a selected line shows "Add text" at half its text colour's opacity over its middle while the pointer is on it, 14 px (12 px on a Horizontal line). The pointer over those words is `text`. A click on them opens a text box there. The text is drawn in the line's text colour, 14 px, centred above the line's middle and turned with the line. A double click on the line does nothing. A Rectangle's hint and text are in its text colour #9c27b0.

| Tool | Where the text stands |
|---|---|
| Trendline, Ray, Extended line | centred above the middle of the segment between the two points, turned with it, and never upside down: a line running right to left has its text read left to right |
| Horizontal line, Horizontal ray | centred on the line's visible part, above it (P: the dialog's "Middle" and "Bottom" defaults weren't seen drawn), 12 px for the Horizontal line |
| Vertical line | turned a quarter, beside the line at the middle of the pane's height (P: "Text orientation: Vertical") |
| Rectangle | in the box's middle (the dialog's "Inside" and "Center") |
| Parallel channel | 11 dp above the upper line's left end, along the line, left-aligned, 14 px (measured, section 30.5: the upper of the two lines, whichever point made it; the dialog's "Top" and "Left") |
| The three ranges | in the middle of the box, centred both ways, 12 px, in the text colour, selected or not (measured, section 30.5). Their Text tab has its text row |

Crossline, Fib retracement and the positions have no text. The text is written to `text`, and its colour is `style.textColor`, which the toolbar's text colour control has been writing since PR 5.

- [ ] **Step 1: Write the failing tests:** `TestTheHintShowsOnASelectedHoveredLine` (a label "Add text" with `Hint`, at the text colour's half opacity, on the middle; not when only selected, not when only hovered, not when the line has a text); `TestHintSizeOnAHorizontalLine` (12); `TestLineTextIsTurnedWithTheLine` (a line rising at 30°: `Angle` is −30° in radians and the label sits above the middle); `TestLineTextIsNeverUpsideDown`; `TestRectTextIsInTheMiddle`; `TestChannelText` (11 dp above the upper line's left end, with the third point above and below the first line); `TestVLineText`; `TestARangesTextIsInTheMiddle` (a Price range and a Date range: the label's middle on the box's, 12 px; section 30.5); chart: `TestAPressOnTheHintAsksForTheBox` (`DrawText` with the drawing's id, not `Pending`, and no drag starts); `TestThePointerOverTheHintIsText`; `TestADoubleClickOnALineDoesNothing`; shell: `TestLabelALine` (select, hover, click the hint, type "breakout", click elsewhere: one `Update` whose drawing has `text`, and an undo entry `change trendline text`, as TradingView's stack names a channel's `change parallel channel text`: section 30.6); `TestALinesTextIsInTheBrowsersFile` (the saved JSON has `text` and every key it had before).
- [ ] **Step 2: Run** `go test ./internal/desktop/drawings/ ./internal/desktop/chart/ ./internal/desktop/shell/ -run 'Hint|LineText|RectText|ChannelText|VLineText|ARangesText|DoubleClick|LabelALine|ALinesText'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the three packages; the goldens of PRs 4, 6 and 7 are unchanged, since none of their drawings has a text or is both selected and hovered. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Label a line or a rectangle through its Add text hint"`

---

### Task D58: Exit checks, golden images and the comparison

**Files:**
- Create: `internal/desktop/shell/exit_text_test.go`, `internal/desktop/chart/golden_cases_text_test.go`, `internal/desktop/shell/golden_cases_text_test.go`, and the images

- [ ] **Step 1: Write the exit tests:** `TestExitText` (1 press and a typed text, 0 handles, "drawn"); `TestExitNote` (2 presses and a text, 2 handles, "skipped"). `checkTool` types into the box when the tool's behaviour has `Text`. Add both to the op-build test's mix.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run Exit`. Expected: PASS, and with PRs 3 to 8 merged all 17 tools have a passing exit test: `go test ./internal/desktop/shell/ -run Exit -v | grep -c '^--- PASS: TestExit'` prints 19 (17 tools, Measure and Zoom).
- [ ] **Step 3: Golden images,** both themes at 1× and 2×: `draw-text`, `draw-text-browser` (the browser's box), `draw-note-selected`, `draw-line-text` (a rising Trendline with a text, a Horizontal line with one, a Rectangle with one), `draw-line-hint` (the hint on a selected line under the pointer); the shell's `draw-textbox` (the box open and empty with its placeholder and caret) and `draw-settings-textarea` (a Text's dialog). Take them from `golden-diff`, look, commit.
- [ ] **Step 4: Compare** with the widget, both themes: a Text and a Note placed at the same point; a Trendline's hint and text. By number against 25.1 and 25.4. List what differs.
- [ ] **Step 5: Commit** `git commit -m "Exit checks and golden images for Text, Note and text on drawings"`

---

### Task D58a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)", "Limits")

- [ ] **Step 1: Write.** Text and Note, how to type and finish, how to label a line ("select it, point at it, click Add text"); the list of tools now has all seventeen. "Limits" says which of them today's browser version shows and which it keeps without showing (Crossline, Price range, Date range, Note).
- [ ] **Step 2: Check** in the app.
- [ ] **Step 3: Commit** `git commit -m "README: text, notes and labels on drawings; all seventeen tools"`

## Self-review notes

- **Design table rows covered:** Text (1 click; none drawn; text colour, font size; drawn) and Note (2; point, label; line, background, text colour; skipped, kept); the design's "Text" paragraph.
- **Measurements used:** 25.4's two rows and the text box's paragraph; 25.1's "Text on a line"; 25.5's text field sizes through PR 5.
- **Checked in the code:** `kit.TextField` wraps a `widget.Editor` and is one line today, with `Bare` for a field without a line or ring; `FocusSet.Typing` is what `readKeys` asks before reading any key; the browser's `text` case draws `d.text || "Note"` at 13 px with `label(…, d.color || COLORS.line)`, a box 18 px high padded by 5.
- **Measured by PR 0 (section 30.5, 30.6):** Esc keeps what was typed, an empty new Text goes, where a channel's and a range's text stand, and a new Text's two undo entries.
