# Stage 2, PR 11: The Page, the Round Trips and the Owner's Checks Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make stage 2 work in the page at `/app` as it does in the window: its keys, a touch screen and the lack of a hover, the pointer shapes and the right click; prove the saved drawings go back and forth with today's browser version; measure both surfaces against their limits with drawings on the chart; and put the stage before the owner.

**Architecture:** Nothing of stage 2's shell, chart or kit is written twice. This pull request touches the thin layer stage 1c put around the shell (`internal/webclient/keys.go`, `cmd/tradecraft-web`, `chart/touch.go`) and adds a `Touch` mode to the chart's drawing input. The rest is checking: scripted round trips in the owner's Chrome against today's version at `/`, the measured runs, and a checklist.

**Tech Stack:** Go 1.27.1 with `GOOS=js GOARCH=wasm`, `syscall/js` in `js && wasm` files only, the Playwright tools.

**Spec:** parity design "How it is built" (what differs per surface, the limits), "Exactly like TradingView" ("In the browser"); stage 1c's plan (Tasks W5, W6, W7, W9, W12) and its table of what Gio's browser backend does; desktop design "Stages / 2" (the exit table's "opens in browser"). Overview: `2026-12-08-stage-2-overview.md`.

## Global Constraints

The overview's and stage 1c's apply. For this PR:

- Branch `app/stage-2-11-web-and-checks`, cut from the branch that has PRs 1 to 10 and stage 1c. It can't start before stage 1c is merged and its go/no-go (Task W12) has passed.
- Stage 1c's rule that the page binds nothing with `⌘` or Ctrl alone gets four exceptions, each cancelled only while no text field has the keyboard: `⌘Z`, `⌘Y` (Ctrl + Z, Ctrl + Y off the Mac), `⌘⌥H` and, inside the chart, nothing else. The browser's own zoom, reload, find, new tab, close tab, address bar and Back keep working, and Task D69 tests each.
- `Backspace` and `Delete` remove the selected drawing and must never take the page back.
- What only a browser or a person can check is a numbered check in Task D72 or D75, not a Go test.
- A touch screen gets no hover: nothing in stage 2 may be reachable only by hovering.

## Review Focus

- **A key the browser wants too.** `⌘Y` opens Chrome's and Safari's history on a Mac. Expected: with the chart focused it redoes and no history opens; with the address bar or a text field focused it does what the browser or the field does. Task D69 `TestRedoIsCancelledOnlyOverTheChart`, check D72 C2.
- **A finger is not a pointer.** A tap on a 2 dp line, a drag that starts on a handle the finger covers, two fingers landing while a tool is armed. Expected: the line is hit within 12 dp; a handle drag starts within 16 dp (P); two fingers always zoom and pan and never place a point. Task D70 `TestTwoFingersNeverPlaceAPoint`.
- **Both versions open on the same data folder.** Expected: a drawing made in either shows in the other after its reload (today's version) or at once (the page), and neither's save drops a key of the other's. Check D72 B1 to B8.

---

### Task D69: The page's keys

**Files:**
- Modify: `internal/webclient/keys.go`, `internal/webclient/keys_test.go`, `cmd/tradecraft-web/keys.go` (`js && wasm`)

**Interfaces:**
- Consumes: stage 1c's `webclient.Key` and its table of which keys to forward (Task W5); the shell's `bindings` with their `Web` flags; the catalogue's tool keys.
- Produces: the forwarding table gains stage 2's keys, and a `Cancel bool` in its answer: the page calls `preventDefault` for the key.

Why each needs care (stage 1c's table of Gio's backend): with no text field focused, keys reach the shell only when the page forwards them; on a Mac a key pressed with `⌥` has another character as its `key` (`⌥T` is `†`, `⌥H` is `˙`, `⌥J` is `∆`, `⌥V` is `√`, `⌥C` is `ç`, `⌥F` is `ƒ`, `⌥⇧R` is `‰`), so it is forwarded by its `code` (`KeyT`); and the browser acts on some keys unless the page cancels them.

| Key | Forwarded as | Cancelled |
|---|---|---|
| `⌥T`, `⌥F`, `⌥⇧R`, `⌥H`, `⌥J`, `⌥V`, `⌥C` | the letter of `code`, with Alt (and Shift) | yes: on Windows, Alt + a letter opens a browser menu in Firefox |
| `⌘Z`, `⌘Y` on a Mac; Ctrl + Z, Ctrl + Y elsewhere | Z or Y with `key.ModShortcut` | yes, while no text field has the keyboard |
| `⌘⌥H` | H with both | yes, if the event arrives at all |
| `Backspace`, `Delete` | as they are | yes, while no text field has the keyboard |
| `Escape` | as it is | no |
| `Shift` held during a click | nothing to forward: the pointer event has it | no |

- [ ] **Step 1: Write the failing tests** in `keys_test.go`, on `webclient.Key` values as a Mac's and a Windows machine's browser send them: `TestOptionLettersGoByCode` (each of the seven: forwarded as its letter with Alt); `TestUndoAndRedoAreCancelled` (`metaKey` + `z` on a Mac, `ctrlKey` + `z` on Windows: forwarded, `Cancel`); `TestRedoIsCancelledOnlyOverTheChart` (`OnTextArea` true: not forwarded, not cancelled); `TestBackspaceIsCancelled` (and not when on the text area); `TestTheBrowsersOwnKeysAreLeftAlone` (`⌘T`, `⌘W`, `⌘L`, `⌘N`, `⌘R`, `⌘F`, `⌘+`, `⌘−`, `⌘0`, `F5`, `F12`: neither forwarded nor cancelled); `TestARepeatedKeyIsForwardedAsARepeat` (so that a held `⌥H` places one line, as the shell's held-key rule has it); `TestComposingKeysAreNotShortcuts`.
- [ ] **Step 2: Run** `go test ./internal/webclient/ -run 'OptionLetters|UndoAndRedo|RedoIsCancelled|Backspace|TheBrowsersOwnKeys|ARepeatedKey|Composing'`. Expected: FAIL.
- [ ] **Step 3: Implement,** and have `cmd/tradecraft-web/keys.go` call `preventDefault` when `Cancel` is set.
- [ ] **Step 4: Run** `go test ./internal/webclient/... && GOOS=js GOARCH=wasm go vet ./cmd/tradecraft-web/ && build/wasm-imports.sh`. Expected: PASS, the script silent.
- [ ] **Step 5: Try it** at `/app` in Chrome on the Mac: `⌥T` arms Trendline; `⌥H` drops a line; `⌘Z` and `⌘Y` undo and redo and no history page opens; `⌫` removes a drawing and the page stays; `⌘⌥H`: note whether the page gets it or macOS hides the other applications, and if the system takes it, list it as a difference that stays in the page on a Mac, where the Hide button is the way.
- [ ] **Step 6: Commit** `git commit -m "Page: forward the drawing shortcuts, and keep undo, redo and Backspace from the browser"`

---

### Task D70: Touch, and a screen without hover

**Files:**
- Modify: `internal/desktop/chart/touch.go`, `draw_input.go`, `touch_test.go`, `internal/desktop/shell/drawmodes.go`, `cmd/tradecraft-web/main.go` (tells the shell when the last pointer was a finger)

**Interfaces:**
- Consumes: stage 1c's `touch.go` (one finger drags, two zoom and pan, a tap is a click); `DrawMode.Touch` (Task D13); `BodyReach` and `HandleReach` (Task D18b: the mouse's, measured, section 30.2); `Chart.HoldTip`; `DrawMenu`.
- Produces: `func (s *Shell) SetTouch(on bool)`: the last pointer event was a touch. `drawings.TouchTolerance = 12` and `TouchHandle = 16` (dp, (P)), used in place of `BodyReach` and `HandleReach` while the last pointer event was a touch; a body's is measured from the line's centre, as the mouse's half width plus 3 dp is (section 30.2).

TradingView on a touch screen wasn't measured; the rules are proposals (P) that follow from stage 2's mouse rules and stage 1c's touch rules, and Task D75 puts them before the owner on a real device:

| With a finger | Does |
|---|---|
| A tap with a tool armed | sets a point where it lifted, as a press does with a mouse; there is no preview between taps, only the points set |
| One finger dragged with a tool armed | sets the first point at the touch and shows the preview to the finger, as a mouse's press and drag does; lifting leaves the tool waiting |
| Two fingers, tool armed or not | zoom and pan (stage 1c), and never set a point; a point set by the first of two fingers within 150 ms is taken back |
| A tap on a drawing | selects it, within 12 dp |
| Handles | drawn only for the selected drawing (no hover); a drag starts on one within 16 dp |
| A drag on a selected drawing's body | moves it; on an unselected one, pans |
| A long press on a drawing (the hold tip's delay) | opens its menu, as a right click does |
| A long press on empty chart | the values tooltip (Task D65), which is TradingView's own touch gesture |
| The crosshair | stage 1c left it to this stage: it shows at a tap and stays until the next tap elsewhere |
| Tooltips | none: a flyout row's name is on the row, and a toolbar button's name isn't shown. The description is reachable through the flyout's long press on a row (P) |
| The text box | focusing it brings up the screen's keyboard (stage 1c's W5 covers the text area) |

- [ ] **Step 1: Write the failing tests:** chart: `TestATapPlacesAPoint` (`pointer.Touch` press and release 2 px apart with a tool armed: one point at the release); `TestAFingerDragPreviews`; `TestTwoFingersNeverPlaceAPoint` (a second finger 100 ms after the first, tool armed: no point, and the view zoomed); `TestATapSelectsWithinTwelveDp` (11 dp from the line: selected; 13: not); `TestNoHoverHandlesOnTouch` (`DrawMode.Touch`: the unselected drawing under the finger shows no handles); `TestAHandleDragStartsWithinSixteenDp`; `TestALongPressOnADrawingAsksForItsMenu`; `TestALongPressOnEmptyChartIsTheHoldTip`; `TestTheCrosshairStaysAfterATap`. Shell: `TestSetTouchWidensTheTolerance`; `TestAMouseAfterAFingerIsAMouseAgain`.
- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ ./internal/desktop/shell/ -run 'ATap|AFingerDrag|TwoFingersNever|NoHoverHandles|AHandleDragStarts|ALongPress|TheCrosshairStays|SetTouch|AMouseAfter'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** both packages and `GOOS=js GOARCH=wasm go vet ./internal/desktop/chart/ ./cmd/tradecraft-web/`. Expected: PASS.
- [ ] **Step 5: Try it** at `/app` in Chrome's device emulation with touch on: a Trendline with two taps, select, move, the menu by long press, pinch to zoom with a tool armed. The real device is check D75 E.
- [ ] **Step 6: Commit** `git commit -m "Drawings with a finger: taps place points, wider targets, and a long press for the menu"`

---

### Task D71: Pointer shapes and the right click in a page

**Files:**
- Modify: `cmd/tradecraft-web/` (only if a check below fails), `internal/desktop/chart/cursor.go` (only for a fallback)

What stage 2 left for the page (overview, "What needs stage 1c"). Each item is tried first; code follows only where the page differs from the window.

- [ ] **Step 1: The hidden pointer.** At `/app` pick the Dot cursor and the Eraser: the system's pointer is gone over the chart (Gio sets the canvas's CSS `cursor` to `none`) and our dot or eraser is drawn. If the system's pointer stays, set the canvas's `cursor` from `cmd/tradecraft-web` when the chart's cursor is `CursorDot` or `CursorEraser`. In Chrome, Firefox and Safari.
- [ ] **Step 2: The other shapes.** `pointer` over a drawing, `default` over a round handle, `ns-resize` and `ew-resize` over the square ones, `text` over the "Add text" hint, `grab` over the toolbar's grip: read the canvas's computed `cursor` through the Playwright tools for each.
- [ ] **Step 3: The right click.** A right click on a drawing, on the chart, on the price axis and on the time axis opens our menu and never the browser's; a right click on the header, where the app has no menu, opens nothing (P: tradingview.com's own page was seen to cancel the browser's menu on its chart; elsewhere it wasn't checked). On a Mac's trackpad, a two-finger click is a right click. Ctrl + click on a Mac: note what Gio reports, and if it is a primary press with Ctrl, treat it as a secondary press in the chart's input, as macOS does everywhere.
- [ ] **Step 4: The clipboard.** "Copy price" in the chart's menu puts the price on the clipboard on `http://localhost` and on `http://<the machine's address>:3777`, which isn't a secure context (stage 1c's W5 has the page's own copy path for that).
- [ ] **Step 5: Write the tests** for whatever code steps 1 to 4 needed, in the package that got it, and run `go test ./internal/desktop/... ./internal/webclient/...` and the `wasm` job's commands. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Page: the drawing cursors and right-click menus behave as in the window"` (or, with no code change, record the four results in the pull request and skip the commit).

---

### Task D72: Round trips with today's browser version

**Files:**
- No new file: the checks and their results go into the pull request's description.
- Modify: `internal/state/testdata/drawings-v2.json` (only if a check finds the fixture isn't what the app writes), `web/test/drawings.test.mjs`

**Interfaces:**
- Consumes: `drawings-v2.json`; `TestRoundTrip` (D1); `the v2 fixture survives a save` (D2); the node tests of D3; every `TestExit…`'s save and reload checks.

What tests already hold: Go reads and writes the fixture unchanged; the browser's save keeps every key of it; the browser draws the 13 types it knows and skips the four it doesn't; each tool's saved form equals its fixture entry. What is left is the two programs running on one data folder, which the exit table calls "opens in browser".

Setup for every check: a temp folder with a copy of the owner's `data/`, the desktop app started with `-home <temp> -port 3790`, today's version at `http://localhost:3790/` and the page at `http://localhost:3790/app`, both in the owner's Chrome through the Playwright tools.

- [ ] **Step 1: Run the checks** and write each result into the pull request:

**A. The fixture.** With `drawings-v2.json` as the folder's `state.json`:
1. The app shows all 17, and neither shows the `pitchfork`.
2. Today's version shows the 13 it knows as the design's table says ("drawn", the Fib "with the browser's levels", the positions "target from `target`", the measure "as the browser's measure") and none of Crossline, Price range, Date range and Note; a click where one of those four is selects nothing.
3. In today's version, drag a Trendline and reload the app: only that drawing's points differ in `state.json` (compare with the fixture by key), and every v2 key of every drawing is still there.
4. In today's version, drag the body of the long position: `target` moved by the entry's change, and `rr` is the ratio.
5. The locked drawing can't be dragged in today's version; the hidden one isn't shown in either.

**B. Each tool, made in the app.** For each of the 17: draw it in the window, wait for the save, reload today's version.
1. to 7. The seven line tools: six drawn where the app has them, to the pixel of the bar; Crossline absent.
8. Parallel channel: both lines parallel, the same width.
9. Fib retracement: the browser's eight grey levels on the same two prices.
10. and 11. Long and Short position: entry, stop and target on the same prices.
12. to 14. Price range and Date range absent; Date and price range drawn as the browser's measure.
15. Rectangle: purple, as in the app.
16. Text: the text, white on a box in its colour.
17. Note: absent.
Then in today's version draw one Trendline, reload the app: it is there, blue, 2 px, and all 17 are unchanged in the file.

**C. Both ways at once.** The window and the page open on the same folder:
1. A drawing made in the window shows in the page without a reload (stage 1c's state event), and the reverse.
2. `⌘Z` in the page takes back the page's own last edit and not the window's.
3. A drawing dragged in the window while it is selected in the page stays selected there and moves.
4. Remove all in the page, undo in the page: the window shows them gone and back.
5. Today's version, open in a third tab, saves a watchlist change meanwhile: no drawing changes.

**D. Other timeframes, types and zones,** in the window and in the page:
1. A Trendline drawn on 1h, seen on 1D, 1W and 5m: in the app its ends are on the bars that hold their times (decision 1, measured, section 30.1); in today's browser version between the bars, its own rule (overview, "Departures"); back on 1h, on its two bars in both.
2. The same on Heikin Ashi, Renko, line break, Kagi, range bars and point & figure: drawn, selectable, and a new point snaps to a brick.
3. With the clock on UTC and on the local zone: the drawing on the same bars; the selected drawing's time labels in the chosen zone.
4. On a live 1m chart for five minutes: a Horizontal ray starting two bars right of the last bar is on its bar when that bar arrives; a Long position's trace and "Open PnL" follow each tick; a drag isn't disturbed by a tick.
5. With an RSI and a MACD pane: a Vertical line through all three; a click in a pane with a tool armed places nothing; removing the RSI moves no drawing.
6. In log, percent, indexed and inverted scales: a Trendline's ends stay on their bars and prices; a Fib's levels are at its prices.

- [ ] **Step 2: Fix** what fails in the branch it belongs to, each as its own commit with a test, and run the check again.
- [ ] **Step 3: Commit** any fixture or test change: `git commit -m "Round-trip fixes found with today's browser version"`.

---

### Task D73: The limits, with drawings

**Files:**
- Modify: `cmd/tradecraft-desktop/perf.sh`, `docs/desktop-perf.md` ("Stage 2: drawings"), stage 1c's measuring script and its results file (as Task W9 left them)

**Interfaces:**
- Consumes: the overview's "Performance budgets"; Task D18's measured runs; stage 1c's Task W9 method.

- [ ] **Step 1: The window,** on the reference Mac with the 50k × 1h fixture, the Mac unlocked and quiet (ask the owner for a time): Task D18's runs again, now with all 17 tools in the mix of 200 (and of 1,000 for the footprint): idle frames and CPU over 10 s; footprint at 20 s and 30 s; panning's build p99 and frame p99; dragging one drawing; a live symbol with 200 drawings for 60 s. Each beside its bound.
- [ ] **Step 2: The page,** in Chrome on the same Mac by stage 1c's method: the load's size with gzip against 8 MB and against stage 1c's own number (the growth against the 400 KB proposal); first chart; panning 1,280 candles with 200 drawings (at least 55 frames a second); idle with 200 drawings (no frames); WebAssembly memory with 1,000 drawings. Firefox and Safari: recorded, not limited.
- [ ] **Step 3: Record** both tables in `docs/desktop-perf.md`. A missed bound is reported with its number and looked into before the pull request is opened; it isn't a reason to change the bound.
- [ ] **Step 4: Commit** `git commit -m "Measure both surfaces with drawings on the chart"`

---

### Task D74: The README

**Files:**
- Modify: `README.md` ("What's in it", "Desktop app (preview)", "How it's built", "Limits", "Where it's going")

- [ ] **Step 1: Write.** "What's in it" names the drawing toolbar with its seventeen tools on both surfaces. The page's section (stage 1c's) says what differs there: which keys the browser keeps, that a touch screen has no tooltips and gets wider targets, and what a long press does. "How it's built" gets the measured numbers of Task D73 in one line with the link. "Limits": the tools that aren't built yet (stage 7), no favourites, no object tree, no templates, no alert on a drawing in the Go app; that today's browser version shows 13 of the 17 and keeps the rest. "Where it's going" marks stage 2 as built and names stage 3.
- [ ] **Step 2: Check** every command and key the changed sections name.
- [ ] **Step 3: Commit** `git commit -m "README: the drawing toolbar on the desktop and in the browser"`

---

### Task D75: The owner's hands-on checks

Only the owner can do these: they need a person, a Mac, a Windows machine, the three browsers and a touch screen. Every item ends with accept or reject in the pull request. Use a copy of the data, never the live folder: `cp -R <checkout>/data /tmp/tc-check/data`, then `-home /tmp/tc-check -port 3790`.

**A. The exit table** (design, "Stages / 2"), for each of the 17 tools, in the window on macOS and on Windows, and at `/app` in Chrome:

1. **Place** it with the clicks the table gives.
2. **Select** it with a click; click beside it to deselect.
3. **Move** it by its body.
4. **Handles:** drag each one the table lists.
5. **Style:** use each control the table lists in the floating toolbar.
6. **Save:** look at the drawing in `state.json`: it has the type id of the table and the keys its plan file gives.
7. **Reload:** quit and start again: it is where it was and looks the same.
8. **Opens in browser:** open `http://localhost:3790/` (today's version): it is drawn as the table says, or absent and still in the file after a change made there.

Then Measure, Zoom in and Zoom out: place and dismiss.

**B. What an agent couldn't see or press**

1. `⌥T`, `⌥F`, `⌥⇧R`, `⌥H`, `⌥J`, `⌥V`, `⌥C` on a real keyboard, U.S. and the owner's own layout, on macOS and Windows. `⌥I`'s accent (stage 1b's check B3) with a drawing selected.
2. `⌘⌥H` on macOS: Hide all toggles and the other applications aren't hidden.
3. `⌘Z` and `⌘Y`, and the Edit menu's Undo and Redo (`⇧⌘Z`), with and without a text field focused.
4. Shift while placing a Trendline's second point; `⌘` held to turn the magnet the other way.
5. A trackpad: two-finger scroll and pinch with a tool armed still zoom and pan; a two-finger click opens the menus.
6. The Dot and Eraser pointers hide the system's.
7. Idle: a closed market's chart with fifty drawings and one selected stays at 0.0% CPU apart from the clock's minute.
8. Typing a Text with an input method for another language, in the window and in the page.

**C. Against TradingView** (the widget or the signed-in chart beside the app, same theme, same size)

1. Each pull request's list of differences, accepted or rejected line by line: PR 2 (a selected Trendline), PR 3 (the column and flyouts), PR 4 to 9 (each tool), PR 5 (the toolbar, the dialog, the menu), PR 10 (the chart's menus and controls).
2. The overview's decisions 1 to 26, each accepted or overruled; an overruled one becomes a task.
3. Every row of the overview's "What couldn't be measured" that is still (P) after PR 0: with the signed-in page open, try it and say what TradingView does.
4. The icons: the gallery's sheet beside TradingView's column. Each is ours and in the same family.
5. The tooltips' second lines: read all of them once; they are in our words and say what a beginner needs.

**D. Golden images.** In each pull request's files view, look through the new PNGs.

**E. A touch screen** (a tablet or a touch laptop at `/app`): the rules of Task D70's table, one by one; then the same gestures on tradingview.com on that device, and say where TradingView differs.

**F. The three browsers.** Chrome, Firefox and Safari on macOS, Chrome and Firefox on Windows: draw one of each tool, undo, redo, type a Text, open each menu. Frame rate while panning 200 drawings looks smooth.

- [ ] **Step 1:** The controller posts sections A to F as a checklist in this pull request's description and links the other eleven.
- [ ] **Step 2:** The owner works through it; each reject becomes a fix task on the branch it belongs to.
- [ ] **Step 3:** When A passes for all 17 tools on both surfaces and the round-trip tests are green, stage 2's exit is met.

## Self-review notes

- **Parity design coverage:** "what differs per surface" (D69 for the keys the browser keeps, D70 for touch, D71 for the page's menus and clipboard); the limits (D73); "compared at the end of each stage" (D75 C).
- **Depends on stage 1c** throughout: `webclient.Key` and the forwarding table (W5), `chart/touch.go` (W6), the right click and the address (W7), the measuring method (W9), the state event (W2 and W3) for check C.
- **Not Go tests on purpose:** D71's four checks and D72's and D75's lists, which need a real browser, two programs on one folder, or a person.
- **The (P) rules of D70** have no TradingView measurement behind them; D75 E is where they are confirmed or changed.
