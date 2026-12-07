# Stage 1b, PR 2: Widget Kit, Icons and Tooltips Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the widgets the shell is made of (buttons, toggles, tooltips, toasts, text fields, menus, flyouts, dialogs, tabs, lists and tables), the icon generator with the icons 1b needs, and the test harness that drives them through Gio's input router and compares them with golden images.

**Architecture:** `internal/desktop/kit` holds immediate-mode widgets in Gio's style: a struct keeps the state, `Layout` draws it, a method reports what happened. Popups (menus, flyouts, dialogs, tooltips, toasts) are drawn above the content by one `kit.Host` through `op.Defer`. `internal/desktop/icons` turns SVG sources into Go tables at `go generate` time. `kit/kittest` is a window without a screen; `internal/desktop/goldentest` is 1a's golden comparison, moved out of the chart package so every package uses the same rule.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3`, Inter. No new module dependencies (`gioui.org/x` is not used).

**Spec:** parity design "Exactly like TradingView" (the colours, Task 17a; the comparison, Task 18); desktop design "UI building blocks", "Rendering and text", "Testing"; TradingView spec sections 1.1 (button, tooltip and flyout measurements), 1.13 (colour tokens), 3 (modifier table, text fields), 5 (icon language). Sizes of everything the browser UI already has come from `web/css/app.css`. Overview: `2026-12-07-stage-1b-overview.md`.

## Global Constraints

The overview's Global Constraints apply. For this PR in particular:

- Branch `desktop/stage-1b-2-kit`, cut from `desktop/stage-1b-1-state` (it uses nothing of PR 1 and can be built at the same time in another worktree).
- The package is `internal/desktop/kit`, not the design's `internal/desktop/widget`: every file in it imports `gioui.org/widget`.
- A widget asks for a frame only when something changes. The timed ones (tooltip delay, toast expiry) ask for exactly one frame at their deadline with `op.InvalidateCmd{At: …}`. No animation loops. `kittest.Window.Wakeup` lets tests check this.
- Lengths are dp and text sizes sp, converted with `gtx.Dp` and `gtx.Sp`. Rectangles that are 1 dp lines are `max(1, gtx.Dp(1))` device pixels.
- Colours come from `kit.Theme`. Translucent fills over a known background go through `theme.ForLinearBlend`, as the chart's do (1a Ruling T).
- Icons are our own drawings. Nothing is traced from TradingView.
- Tasks 11 to 17 each add their widget to the gallery (`kit/gallery.go`) as they go; Task 18 turns the gallery into golden images.
- Tasks 8 to 17 are built (branch `desktop/stage-1b-2-kit`; at `73b1d06` it has Tasks 8 to 15 and 17, and Task 16 was with its implementer). Their sections below are the plan they were built from and are kept for the record. Where the code differs, the code counts, and "As built" says where. What is left to build is Task 17a, Task 18 and Task 18a.

## As built

What later pull requests have to know, from the branch and its ledger (`.superpowers/sdd/2026-12-07-stage-1b-pr2-widget-kit/progress.md`, the reports' "Fix round" sections, `tv-measured.md`).

- **The host is the theme's.** `kit.Theme` has a field `Host *Host`. A window has one theme and one host; when it switches themes, the new theme gets the old one's host. Widgets that show something above the window reach it through `th.Host`: `Select.Layout(gtx, th)` takes no host, a `Button` with a `Tip` reports its hover by itself.
- **A popup hangs from a widget, not from a rectangle.** `Popup.From` is a `kit.Anchor`, which a `*Button` is; the host finds the button in the frame's operations. `Popup.Anchor` (a rectangle in window pixels) is for a place that isn't a widget, such as a right click. `Button` has no `Rect()`. `Menu.Open(h, from Anchor)` and `Menu.OpenAt(h, at image.Rectangle)`; `Host.Hover(gtx, a Anchor, tip)`. A modal popup can't hang from a button of the window's content, which is laid out without events under it.
- **The window lays its content out, the host doesn't.** The shell calls its content with `gtx.Disabled()` while `th.Host.Modal()`, then `th.Host.Layout(gtx, th)`, and reads no key in the content while `th.Host.Any()`.
- **Presses and the focus.** A press on a button takes the keyboard from a text field and doesn't give it to the button (Ruling 1b-M). A press outside closes the non-modal popups from the top down until one contains it or hangs from what was pressed (Ruling 1b-L).
- **Text fields.** `FocusSet.Typing` is asked once per frame, before the first key is read; keys read in that frame reach a field through `Insert`. To open a field with a letter in it: `Focus` first, `SetText` after. A list that moves with Up and Down reads them before it calls a method of the field that takes a context. The field has its platform's editing keys and its own undo. It has no 48 dp size and no error ring; PR 3's Task 27 adds them.
- **Scrolling.** `kit.Scroll(gtx, th, sb *kit.Scrollbar, hovered, start, end)`: the scrollbar's state is the kit's own type, not `widget.Scrollbar`. `List` has `InView()`, and `ListItem` and `ListGroup` draw the usual rows. `Table`'s column widths include 8 dp of padding at each side. It has no marked row and no headings that stay; PR 5's Task 34 adds them.
- **Text.** `Theme.Label` is one line; `Theme.Wrapped` wraps. Inter has `⌃ ⌥ ⇧ ⌘ ⌫ ↵ ✓`.
- **Tests.** `kittest.Window` lays out a frame after an event only when Gio's window would (Ruling 1b-F), so some tests call `Frame()` themselves. `Send(events...)` gives it several events before it draws, for typing faster than frames. `Texts()`, `Find(text)` and `FindButton(name)` say what was drawn where, through Gio's semantics; a button's name is its label, or its tooltip's name when it has only an icon. An editor's text isn't among them: read the field's `Text()`. `Resize`, `Frames()` and `Now()` exist too.
- **Sizes measured on TradingView** replaced the proposed ones in "Sizes and colours" (Ruling 1b-I): the tooltip (shown after about 500 ms, a 150 ms fade, 24 dp high, 4 dp from its button, 13 sp text, padding 3 8, radius 2), the menu with icons (rows 40 dp, padding 2 4, row radius 6, inset 6, icon 28, text 14 sp), the toggle switch (38 × 20, thumb 14), the bottom bar, the range tabs' intervals and the change-interval box. Plain text menus weren't measured and keep 32 dp rows. Task 17a moves these numbers from the ledger into the repository.
- **The shadow** follows Chrome's rendering of today's `--shadow` (Ruling 1b-C), and icon strokes are rounded to whole device pixels (Ruling 1b-H).
- **The golden rule** as `goldentest` has it after 1a's last fixes: at most 0.1% of an image's pixels off by more than 2 of 255, and no 32×32 tile with more than 16 pixels off by more than 3.

## Review Focus

- **A popup near the window's edge.** A menu opened from a button at the right edge, or a tooltip at the bottom, must stay inside the window. Test: Task 12 `TestPopupsStayInTheWindow`.
- **The window shrinks while a dialog is open.** The card keeps a margin and its body scrolls; nothing is drawn outside. Test: Task 16 `TestDialogFitsASmallWindow`.

---

## Sizes and colours

From `web/css/app.css` unless marked TV (TradingView spec) or P (proposed here, to be judged by the owner in Task 52 because the spec gives no number).

| Thing | Values |
|---|---|
| Text | Body 13 sp; Small 12; Tiny 11; Title 15 SemiBold; Strong 13 SemiBold; line height 1.4 |
| Button (`.btn`) | height 28, padding 0 12, radius 4, 1 dp `Border`, fill `Panel`, hover `Hover`. Primary: fill and border `Accent`, text white, hover 10% lighter. Small: height 24, padding 0 8, text 12. Danger: text `Down` |
| Bar button (`.tb`) | height 32, padding 0 9 (icon only: 0 7), radius 4, gap 6, no fill; hover or open: `Hover`; on: text `Accent`. Icon 18 dp |
| Segment (`.tf-group button`) | height 32, min width 34, padding 0 6, radius 4, gap 1; hover `Hover`; active: text `Accent`, fill `AccentSoft` |
| Toggle (TV 3 "Active state") | on: fill `ToggleOnBg`, content `ToggleOnText`, radius 4; armed: fill `Hover` |
| Text field (`.in`) | height 28, 1 dp `Border`, radius 4, fill `Input`, padding 0 7. Big (`.search-in`): height 38, text 15, radius 6, padding 0 12. Focused: border `Accent` (P) |
| Tabs (`.tabs`) | bar height 38, padding 0 6, gap 2, 1 dp `Border` below; tab height 30, padding 0 10, radius 4, text `Muted`; hover and selected: fill `Hover`, text `Text` |
| Dialog (`.modal`) | scrim black at 45%; card top at 9% of the window height, width min(560, 94% of the window), wide min(780, 96%), at most 78% of the height; fill `Panel`, 1 dp `Border`, radius 8, shadow. Head: padding 12 14, Title text, close button, 1 dp `Border` below. Body: padding 12 14, scrolls. Foot: padding 10 14, 1 dp `Border` above, buttons right-aligned, gap 8 |
| List row (`.list .item`) | padding 8 10, radius 4; hover and selected `Hover`; right-hand meta text Small `Muted`. Group header: Tiny, upper case, letter spacing 0.05 em, `Muted`, padding 10 10 4 |
| Table (`table.t`) | text 12; header: Medium weight, `Muted`, padding 6 8, 1 dp `Border` below, stays at the top; cell padding 5 8, 1 dp `Border` below; row hover `Hover`; numbers right-aligned, first column left |
| Scrollbar | 8 dp wide, thumb `Scroll` with radius 4, shown only while the pointer is over the scrolling area |
| Toast (`.toast`) | fill `Panel`, 1 dp `Border`, left edge 3 dp `Accent` (error `Down`, alert `#f7a600`), radius 6, padding 10 12, shadow, at most 360 wide; stacked from 14 dp above the bottom right corner, gap 8; gone after 3.5 s |
| Menu and flyout card (TV 1.1) | fill `MenuBg`, radius 6 (P), shadow, 1 dp `Border` in the dark theme only (P). Menu row: height 32 (P), padding 0 12, Body text, shortcut right-aligned in `Muted`, hover `Hover`. Flyout row: height 40, 28 dp icon, label, shortcut right-aligned in `Muted` (TV). Section header: Tiny, upper case, letter spacing 0.08 em (P), `Muted`, a 1 dp `Border` line above. Picked row in a pick-one menu: fill `ToggleOnBg`, text `ToggleOnText` (TV) |
| Tooltip (TV 1.1) | pill: fill `TooltipBg`, text `TooltipText` Small, key hint after the name in the same colour at 70% (P), padding 5 8 (P), radius 4 (P), 6 dp from its anchor (P); a second line for the description. Shows 500 ms after the pointer rests (P), at once when another tooltip was showing within the last 300 ms (P); hides on leave, press or scroll |
| Shadow (`--shadow`) | `0 8px 32px` black at 45% (dark) or 15% (light) |

New tokens in `theme.Tokens` (TV 1.13): `MenuBg`, `ToggleOnBg`, `ToggleOnText`, `TooltipBg`, `TooltipText`, `ShadowAlpha`. Light: `#ffffff`, `#131722`, `#ffffff`, `#131722`, `#ffffff`, 0.15. Dark: the spec says "sample" for the menu, toggle and tooltip fills, and stage 2 samples them. Until then the dark values are stand-ins (P): `#1e222d` (`Panel`, what the browser's own dialogs and select lists use), `#d1d4dc`, `#131722`, `#363a45`, `#d1d4dc`, and 0.45 from `--shadow`.

---

### Task 8: Test harness: a window without a screen, and golden images for every package

**Files:**
- Create: `internal/desktop/kit/kittest/window.go`, `internal/desktop/kit/kittest/window_test.go`, `internal/desktop/goldentest/goldentest.go` (build tag `golden`), `internal/desktop/goldentest/imgdiff.go`, `internal/desktop/goldentest/imgdiff_test.go`
- Modify: `internal/desktop/chart/golden_test.go` and `imgdiff_test.go` (use `goldentest`; the chart's own helpers go), `build/golden/run.sh`, `.github/workflows/desktop.yml` (`test` job's package list, `golden` and `golden-update` artifact paths)

**Interfaces:**
- Produces:

```go
// package kittest
type Window struct{ /* router, ops, size, metric, now */ }

func New(t *testing.T, size image.Point, scale float32, frame func(gtx layout.Context)) *Window // size in device px; lays out one frame
func (w *Window) Frame()                                   // one more frame
func (w *Window) Move(x, y float32)                        // pointer positions are device px
func (w *Window) Click(x, y float32)                       // move, press, release, with a frame after each
func (w *Window) Drag(x0, y0, x1, y1 float32, steps int)
func (w *Window) Scroll(x, y, dx, dy float32)
func (w *Window) Press(name key.Name, mods key.Modifiers)  // press and release
func (w *Window) Type(text string)                         // a key.EditEvent for the focused field
func (w *Window) Advance(d time.Duration)                  // moves gtx.Now on and lays out a frame
func (w *Window) Wakeup() (time.Time, bool)                // input.Router.WakeupTime: the frame the UI asked for
func (w *Window) Cursor() pointer.Cursor
func (w *Window) Ops() *op.Ops                             // the last frame, for goldentest.Render

// package goldentest (golden tag)
func Render(t *testing.T, ops *op.Ops, size image.Point) *image.RGBA
func Check(t *testing.T, dir, name string, got *image.RGBA) // dir is the package's testdata/golden
```

`goldentest` carries over `checkGolden`, `matchGolden`, `diffImages`, `worstTile`, `renderOps`, `readPNG`, `writePNG` and the `-update`, `-golden-local` flags from the chart's test files without changing the rule (0.1% of pixels over 2/255, and no 32×32 tile with more than 16 bad pixels, 1a Ruling U). Images that don't match go to `build/golden/out/<package name>/`.

`run.sh` gains `-pkg`, a space-separated package list that defaults to `./internal/desktop/chart ./internal/desktop/kit ./internal/desktop/shell`, leaving out those that don't exist yet. The workflow's `golden-update` job uploads `internal/desktop/*/testdata/golden`.

- [ ] **Step 1: Write the failing tests** `kittest/window_test.go`: `TestClickReachesAClickable` (a `widget.Clickable` laid out at (10,10)-(110,50): `Click(50, 30)` makes `Clicked` true once), `TestTypeReachesTheFocusedEditor` (a `widget.Editor` focused with `key.FocusCmd`: `Type("ab")` makes its `Text()` "ab"), `TestAdvanceAndWakeup` (a frame function that executes `op.InvalidateCmd{At: gtx.Now.Add(time.Second)}`: `Wakeup` returns that time; after `Advance(time.Second)` the function saw the later `Now`).
- [ ] **Step 2: Run** `go test ./internal/desktop/kit/...`. Expected: FAIL.
- [ ] **Step 3: Implement** `kittest`, move the golden helpers, point the chart's tests at them.
- [ ] **Step 4: Run** `go test ./internal/desktop/...` and `go vet -tags golden ./internal/desktop/...`. Expected: PASS, and `TestGoldenFilesAreTheCommittedCases` still passes.
- [ ] **Step 5: Push and check CI:** the `golden` job is green with the 64 chart images unchanged.
- [ ] **Step 6: Commit** `git commit -m "Share the golden comparison between packages and add a test window for widgets"`

---

### Task 9: The kit's theme: tokens, text and shadow

**Files:**
- Modify: `internal/desktop/theme/theme.go` (six tokens), `internal/desktop/theme/theme_test.go`
- Create: `internal/desktop/kit/theme.go`, `internal/desktop/kit/text.go`, `internal/desktop/kit/shadow.go`, `internal/desktop/kit/theme_test.go`

**Interfaces:**
- Produces:

```go
type Theme struct {
	theme.Tokens
	Shaper      *text.Shaper
	Font        font.Font
	SmallWeight font.Weight // for text under 13 sp, as chart.Theme has it
}
func NewTheme(t theme.Tokens, shaper *text.Shaper) *Theme

type TextStyle uint8
const (Body TextStyle = iota; Small; Tiny; Title; Strong)

func (th *Theme) Label(gtx layout.Context, s string, st TextStyle, col color.NRGBA) layout.Dimensions // one line, cut off with "…" at gtx.Constraints.Max.X
func (th *Theme) Measure(gtx layout.Context, s string, st TextStyle) image.Point
func Shadow(gtx layout.Context, th *Theme, r image.Rectangle, radius int) // the card's soft shadow, under it
func Fill(gtx layout.Context, r image.Rectangle, radius int, col color.NRGBA)
func Border(gtx layout.Context, r image.Rectangle, radius int, col color.NRGBA) // 1 dp, inside r
```

`Shadow` approximates the CSS blur with 8 nested rounded rectangles from 32 dp outside to the card's edge, each shifted 8 dp down, whose alphas add up to `ShadowAlpha` at the edge. They are separate fills, not one path, so no shape overlaps inside a `clip.Path`.

- [ ] **Step 1: Write the failing tests:** `TestThemesHaveEveryToken` (a table over `theme.Dark` and `theme.Light`: no field of `Tokens` is the zero colour, and the values in the table above; this is the `ThemeFor` table test 1a deferred), `TestLabelCutsLongText` (width 60 px: the label's width ≤ 60 and `Measure` of the full text is wider), `TestSmallTextUsesSmallWeight`.
- [ ] **Step 2: Run** `go test ./internal/desktop/theme/ ./internal/desktop/kit/`. Expected: FAIL. **Step 3: Implement.** **Step 4: Run.** Expected: PASS, and the Gio import check in CI still passes for `internal/desktop/theme`.
- [ ] **Step 5: Commit** `git commit -m "Add the widget kit's theme: menu, toggle and tooltip tokens, text styles and the card shadow"`

---

### Task 10: Icons: the generator and the 1b set

**Files:**
- Create: `internal/desktop/icons/src/*.svg`, `internal/desktop/icons/gen/main.go`, `internal/desktop/icons/gen/svg.go`, `internal/desktop/icons/gen/svg_test.go`, `internal/desktop/icons/icons.go` (`//go:generate go run ./gen`), `internal/desktop/icons/icons_gen.go` (generated, committed), `internal/desktop/icons/icons_test.go`

Can run in parallel with Tasks 9 and 11 to 17: it touches no file of theirs.

**Interfaces:**
- Produces:

```go
package icons

type Icon struct{ /* box, stroke width, path segments */ }

func (ic *Icon) Draw(gtx layout.Context, size unit.Dp, col color.NRGBA) layout.Dimensions

var (
	Indicators, Settings, Moon, Close, Eye, EyeOff, ChevronDown, ChevronUp, ChevronRight,
	Plus, Check, Calendar, Search, Help, Trash, More *Icon
)
```

A source is one `.svg` file with a `viewBox` of `0 0 24 24` and `stroke-width="1.6"` (the browser UI's own icon family, `web/css/app.css` `svg`), or `0 0 28 28` and `stroke-width="1"` (TradingView's toolbar language, spec section 5, used from stage 2). The generator reads `<path d>` with the commands `M m L l H h V v C c S s Q q A a Z z`, `<circle>`, `<line>`, `<rect>` with `rx`, and `<polyline>`; anything else is an error naming the file. It flattens arcs to cubic Béziers and writes each icon as a table of move, line and cubic segments. `Draw` scales the box to `size`, strokes with `clip.Stroke` at `stroke × size / box` device pixels (at least 1), and snaps the coordinates of horizontal and vertical segments to pixel centres when that width is an odd number of pixels, so 1 px lines stay sharp at 1×.

The sources for `Indicators`, `Settings`, `Moon`, `Close` and `Eye` are the path data already in `web/index.html` and `web/js/chart.js` (`ICON`), which are TradeCraft's own. The others are new drawings in the same 24-box family: `EyeOff` is `Eye` with a diagonal; chevrons are two-segment polylines; `Check` a tick; `Plus` a cross; `Calendar` a rounded rectangle with a top bar and two pegs; `Search` a circle with a handle; `Help` a circle with a question mark; `Trash` a bin; `More` three dots.

- [ ] **Step 1: Write the failing tests:** `gen/svg_test.go` `TestParsePath` (`M3 17l5-6 4 3 6-8 3 3` gives five points ending at (21, 9); `M12 4v11M7 10l5 5 5-5` gives two subpaths; an `a` command gives cubics whose end is the arc's end within 1e-9), `TestUnknownElementIsAnError` (`<text>`); `icons_test.go` `TestGeneratedFileIsCurrent` (runs the generator into memory and compares with `icons_gen.go`), `TestEveryIconDraws` (each exported icon at 14, 18 and 28 dp at 1× and 2× adds ops and returns a square of that size).
- [ ] **Step 2: Run** `go test ./internal/desktop/icons/...`. Expected: FAIL. **Step 3: Implement**, draw the sources, run `go generate ./internal/desktop/icons`. **Step 4: Run.** Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Add the icon generator and the icons the shell needs"`

---

### Task 11: Buttons, toggles and shortcut labels

**Files:**
- Create: `internal/desktop/kit/button.go`, `internal/desktop/kit/shortcut.go`, `internal/desktop/kit/button_test.go`, `internal/desktop/kit/shortcut_test.go`, `internal/desktop/kit/gallery.go`

**Interfaces:**
- Consumes: `Theme`, `Fill`, `Border` (Task 9); `icons.Icon` (Task 10).
- Produces:

```go
type ButtonKind uint8
const (Plain ButtonKind = iota; Primary; Danger; Bar; Segment; Tab; Toggle; Ghost) // Ghost: icon only, no fill, Muted until hovered (legend and row buttons)

type Button struct {
	Kind     ButtonKind
	Label    string
	Icon     *icons.Icon
	Small    bool
	On       bool // a toggle that is on, a Bar button whose option is on, the selected Segment or Tab
	Open     bool // its menu is open: drawn as hovered
	Disabled bool
	Tip      Tip  // Task 13; the zero value has no tooltip
	click    widget.Clickable
}
func (b *Button) Layout(gtx layout.Context, th *Theme) layout.Dimensions
func (b *Button) Clicked(gtx layout.Context) bool
func (b *Button) Hovered() bool
func (b *Button) Rect() image.Rectangle // where it was laid out, in window px, for anchoring a popup

type Shortcut struct {
	Mods key.Modifiers
	Key  string // "T", "R", "⌫", "Enter"
}
func (s Shortcut) Label(goos string) string // "⌥T" on darwin; "Alt + T" elsewhere
func (s Shortcut) IsZero() bool
```

`Label` follows the spec's modifier table (section 3): on `darwin` the glyphs `⌃ ⌥ ⇧ ⌘` in that order and then the key with no separator; elsewhere `Ctrl`, `Alt`, `Shift` joined to the key with ` + `, with `key.ModShortcut` and `key.ModCommand` both printed as `Ctrl`. The cursor over a button is `pointer.CursorPointer`. `gallery.go` has `func Gallery(th *Theme) *GalleryPage` that lays out one labelled section per widget; this task adds the buttons section.

- [ ] **Step 1: Write the failing tests:** `TestShortcutLabels` (`{ModAlt, "T"}`: "⌥T" and "Alt + T"; `{ModShortcut | ModAlt, "H"}`: "⌥⌘H" and "Ctrl + Alt + H"; `{ModAlt | ModShift, "R"}`: "⌥⇧R" and "Alt + Shift + R"; `{0, "Enter"}`: "Enter" both), `TestButtonSizes` (at 1×: Plain "Apply" is 28 high and its width is the text plus 24; Small is 24 high; Bar with an icon and "Indicators" is 32 high; a Segment "1m" is at least 34 wide), `TestClickAndHover` (through `kittest`: `Clicked` once per click, `Hovered` after `Move`, none when `Disabled`), `TestButtonReportsItsRect`.
- [ ] **Step 2 to 4:** run `go test ./internal/desktop/kit/ -run 'Shortcut|Button|Click'` (FAIL), implement, run (PASS).
- [ ] **Step 5: Commit** `git commit -m "Add buttons, toggles and per-platform shortcut labels to the widget kit"`

---

### Task 12: The popup host

**Files:**
- Create: `internal/desktop/kit/host.go`, `internal/desktop/kit/host_test.go`

**Interfaces:**
- Produces:

```go
type Placement uint8
const (Below Placement = iota; BelowRight; RightOf; Above; Centered; TopCentered) // TopCentered: a dialog, 9% from the top

type Popup struct {
	Anchor  image.Rectangle // window px; ignored for Centered and TopCentered
	Place   Placement
	Modal   bool            // a scrim under it; presses outside close it and reach nothing else
	Content layout.Widget   // laid out with Max = the window less an 8 dp margin
	OnClose func()          // called once when the host closes it (Esc, a press outside, Close)
}

type Host struct{ /* the open popups, bottom to top */ }

func (h *Host) Open(p *Popup)      // on top; one that is open already moves to the top
func (h *Host) Close(p *Popup)
func (h *Host) CloseAll()
func (h *Host) IsOpen(p *Popup) bool
func (h *Host) Modal() bool        // a modal popup is open
func (h *Host) Any() bool          // any popup but tooltips and toasts is open
func (h *Host) Layout(gtx layout.Context, th *Theme) // call after the window's content, with the whole window as constraints
```

`Host.Layout` records each popup with `op.Record` and adds it with `op.Defer`, so popups are above everything laid out before, in the order they were opened. `Esc` closes the top popup: the host reads `key.Filter{Name: key.NameEscape}` only while `Any()` is true, so Esc reaches the rest of the app otherwise. A press outside every open popup closes the top one; under a modal popup the press goes no further, under a non-modal one it does (TradingView's menus let the click through). A popup is moved to stay inside the window: `Below` flips to `Above` when it doesn't fit below, `RightOf` moves left, and after that the rectangle is clamped to the window with an 8 dp margin. Opening or closing a popup asks for one frame.

- [ ] **Step 1: Write the failing tests:** `TestPopupIsAboveTheContent` (a click on a popup that covers a button reaches the popup's own button, not the one under it), `TestEscClosesTheTopPopupOnly` (two open: Esc closes the second and calls its `OnClose`; again closes the first; a third Esc reaches a `key.Filter` of the content), `TestPressOutside` (non-modal: closes, and the button under the press is clicked too; modal: closes and the button isn't clicked), `TestPopupsStayInTheWindow` (400×300 window: `Below` an anchor at the bottom edge opens above it; `Below` an anchor at the right edge ends at x ≤ 392; a popup wider than the window gets `Max.X` = 384), `TestHostAsksForNoFramesWhenNothingChanges` (three frames with one popup open: `Wakeup` is false).
- [ ] **Step 2 to 4:** run `go test ./internal/desktop/kit/ -run 'Popup|Esc|Press|Host'` (FAIL), implement, run (PASS).
- [ ] **Step 5: Commit** `git commit -m "Add the popup host: layers above the window with Esc, outside presses and edge placement"`

---

### Task 13: Tooltips and toasts

**Files:**
- Create: `internal/desktop/kit/tooltip.go`, `internal/desktop/kit/toast.go`, `internal/desktop/kit/tooltip_test.go`, `internal/desktop/kit/toast_test.go`
- Modify: `internal/desktop/kit/host.go` (the host owns one tooltip and the toast stack), `internal/desktop/kit/button.go` (a button with a `Tip` reports its hover to the host)

**Interfaces:**
- Consumes: `Host`, `Shortcut`, `Theme`.
- Produces:

```go
type Tip struct {
	Name string   // "Indicators"
	Keys Shortcut // printed after the name
	Hint string   // a key hint that isn't one shortcut, such as "or just start typing"
	Desc string   // a second line in plain words (the drawing tools' descriptions, stage 2)
	Side Placement // Below by default; RightOf for the left toolbar
}
func (t Tip) IsZero() bool

// Host gains the field GOOS string: "darwin" prints key glyphs, anything else words (runtime.GOOS when empty).
func (h *Host) Hover(gtx layout.Context, tag any, r image.Rectangle, tip Tip) // call each frame while the pointer is over r
func (h *Host) HideTip()

type ToastKind uint8
const (Info ToastKind = iota; Error; Alert)
func (h *Host) Toast(text string, kind ToastKind)                 // 3.5 s
func (h *Host) ToastFor(text string, kind ToastKind, d time.Duration)
```

Timing is in the sizes table. The host keeps the hovered tag and when the pointer came to rest on it; while waiting it executes one `op.InvalidateCmd` for the moment the tooltip is due, and none while it shows. Any press, scroll or key hides it. Toasts each ask for one frame at their expiry.

- [ ] **Step 1: Write the failing tests:** `TestTooltipShowsAfterTheDelay` (`Move` onto a button with a `Tip`: nothing is drawn for the tip, `Wakeup` is 500 ms away; `Advance(500ms)`: the pill is drawn below the button, centred on it, with the name and "⌥T"; `Wakeup` is false), `TestTooltipHidesOnLeaveAndPress`, `TestNextTooltipIsImmediate` (leave one, enter another within 300 ms: shown in the next frame), `TestTooltipTextPerPlatform` (the host's `GOOS` "windows": "Alt + T"), `TestToastExpires` (shown; `Wakeup` 3.5 s away; after `Advance`: gone, `Wakeup` false), `TestToastsStack` (three: the newest lowest, 8 dp apart, 14 dp from the corner).
- [ ] **Step 2 to 4:** run (FAIL), implement, run `go test ./internal/desktop/kit/` (PASS).
- [ ] **Step 5: Commit** `git commit -m "Add tooltips with a hover delay and toasts, each drawn on one timed frame"`

---

### Task 14: Text fields and who has the keyboard

**Files:**
- Create: `internal/desktop/kit/textfield.go`, `internal/desktop/kit/focus.go`, `internal/desktop/kit/textfield_test.go`

**Interfaces:**
- Produces:

```go
type TextField struct {
	Placeholder string
	Big         bool           // the search field's size
	Centered    bool           // text in the middle (the timeframe field)
	Numeric     bool           // digits, one sign and one decimal mark only
	Width       unit.Dp        // 0: as wide as the constraints
	editor      widget.Editor  // SingleLine, Submit
}
func (f *TextField) Layout(gtx layout.Context, th *Theme, fs *FocusSet) layout.Dimensions
func (f *TextField) Text() string
func (f *TextField) SetText(s string)             // caret at the end
func (f *TextField) Insert(s string)              // at the caret, for keys that arrived before the field had the focus
func (f *TextField) Focus(gtx layout.Context)     // key.FocusCmd; everything is selected when the focus arrives, unless SetText or Insert came after
func (f *TextField) Focused(gtx layout.Context) bool
func (f *TextField) Submitted(gtx layout.Context) (string, bool) // Enter
func (f *TextField) Changed(gtx layout.Context) bool
func (f *TextField) Escaped(gtx layout.Context) bool             // Esc while focused: the field gives up the focus and reports it

// FocusSet knows whether a text field of the window has the keyboard.
type FocusSet struct{ /* the fields laid out in the last frame */ }
func (fs *FocusSet) Typing(gtx layout.Context) bool
```

`Typing` is how the app keeps shortcuts out of text fields (design "Shortcuts"; 1a's carry to 1b). Gio's `key.Filter` without `Focus` matches whatever has the focus, so the shell asks `Typing` before it reads any shortcut filter and reads none while it is true. Each `TextField.Layout` registers its editor with the `FocusSet`; `Typing` asks `gtx.Focused` for each editor registered in the previous frame. `Escaped` reads `key.Filter{Focus: &f.editor, Name: key.NameEscape}`, which matches before the host's Esc, so Esc first leaves the field (spec section 3, "Text fields").

- [ ] **Step 1: Write the failing tests:** `TestTypingGoesToTheField` (focus, `Type("eth")`, `Text()` is "eth", `Changed` true), `TestSubmit` (Enter: `Submitted` returns the text once), `TestPlaceholder`, `TestFocusSelectsAll` (text "BTC", `Focus`, a frame, `Type("E")`: the text is "E"), `TestInsertBeforeFocusKeepsTheText` (`SetText("E")`, `Focus`, `Insert("T")` in the same frame, a frame, `Type("H")`: "ETH"), `TestFocusSetKnowsWhoTypes` (false before the focus, true after, false after `Escaped`), `TestEscLeavesTheFieldFirst` (a focused field inside an open popup: the first Esc makes `Escaped` true and the popup stays open; the second closes the popup), `TestNumericRefusesLetters`, `TestAltLetterTypesNothingUseful` (`Press("L", key.ModAlt)` while focused: no shell filter is read; the test's own `key.Filter{Name: "L", Required: key.ModAlt}` guarded by `!fs.Typing(gtx)` gets no event).
- [ ] **Step 2 to 4:** run (FAIL), implement, run (PASS).
- [ ] **Step 5: Commit** `git commit -m "Add text fields and the focus set that keeps shortcuts out of them"`

---

### Task 15: Menus, selects and flyouts

**Files:**
- Create: `internal/desktop/kit/menu.go`, `internal/desktop/kit/select.go`, `internal/desktop/kit/menu_test.go`

**Interfaces:**
- Consumes: `Host`, `Popup`, `Button`, `Tip`.
- Produces:

```go
type MenuItem struct {
	Label    string
	Icon     *icons.Icon
	Keys     Shortcut
	Checked  bool   // a tick at the left (an on/off entry)
	Picked   bool   // the chosen one of a pick-one menu: dark row
	Disabled bool
	Header   string // when set, the item is a section header and nothing else
	Tip      Tip    // flyout rows: shown to the right of the flyout (design "Tooltips on flyout rows")
}

type Menu struct {
	Items  []MenuItem
	Flyout bool    // 40 dp rows with 28 dp icons, opened RightOf its anchor
	MinW   unit.Dp
}
func (m *Menu) Open(h *Host, anchor image.Rectangle)
func (m *Menu) IsOpen(h *Host) bool
func (m *Menu) Picked(gtx layout.Context) (int, bool) // the index of the item chosen, once; the menu has closed

// Select is a button that shows the current option and opens a pick-one menu below itself.
type Select struct {
	Options []string
	Value   int
	Kind    ButtonKind // Bar in the top bar, Plain in forms
	Width   unit.Dp
}
func (s *Select) Layout(gtx layout.Context, th *Theme, h *Host) layout.Dimensions
func (s *Select) Changed(gtx layout.Context) bool
```

Keys while a menu is open: Down and Up move a highlight over the items that can be chosen, wrapping; Enter picks it; Home and End go to the ends; Esc closes (the host). A menu taller than the window scrolls. A `Select` draws its label, then a 4 dp chevron at the right as `select.tb` has it.

- [ ] **Step 1: Write the failing tests:** `TestMenuPick` (open below a button, click the second row: `Picked` returns 1 once and the menu is closed), `TestMenuKeys` (items: a header, A, a disabled one, B. Down, Down, Enter picks index 3: headers and disabled items are skipped; Up from A wraps to B), `TestMenuRowsAndHeaders` (row height 32 dp, a header draws a divider above it, the picked row has the `ToggleOnBg` fill, shortcuts end 12 dp from the right edge), `TestFlyoutRows` (40 dp, opened to the right of the anchor, a hovered row with a `Tip` shows it to the right of the flyout after the delay), `TestSelect` (shows "Candles"; click, pick "Renko": `Changed` once, `Value` 10, label "Renko"), `TestTallMenuScrolls`.
- [ ] **Step 2 to 4:** run (FAIL), implement, run (PASS).
- [ ] **Step 5: Commit** `git commit -m "Add menus, selects and flyouts to the widget kit"`

---

### Task 16: Dialogs and tabs

**Files:**
- Create: `internal/desktop/kit/dialog.go`, `internal/desktop/kit/tabs.go`, `internal/desktop/kit/form.go`, `internal/desktop/kit/dialog_test.go`

**Interfaces:**
- Consumes: `Host`, `Popup`, `Button`, `TextField`, `Scroll` (Task 17's scrollbar; until then the body uses `layout.List`).
- Produces:

```go
type Dialog struct {
	Title string
	Wide  bool
	Body  layout.Widget
	Foot  []*Button // right-aligned; none: no foot
	Left  layout.Widget // at the left of the foot (a hint text), or nil
}
func (d *Dialog) Open(h *Host)
func (d *Dialog) Close(h *Host)
func (d *Dialog) IsOpen(h *Host) bool
func (d *Dialog) Closed(gtx layout.Context) bool // it was closed by Esc, the close button or a press on the scrim, once

type Tabs struct {
	Labels   []string
	Selected int
}
func (t *Tabs) Layout(gtx layout.Context, th *Theme) layout.Dimensions
func (t *Tabs) Changed(gtx layout.Context) bool

// Field is a form row: a Tiny Muted label over a control. Grid lays fields out in two columns with a 10 dp gap.
func Field(gtx layout.Context, th *Theme, label string, control layout.Widget) layout.Dimensions
func Grid(gtx layout.Context, fields ...layout.Widget) layout.Dimensions
```

A dialog is a modal `Popup` placed `TopCentered`. Tab and Shift+Tab move the focus between its fields only, because nothing behind a modal popup is laid out with input enabled: the host lays the content under a modal popup out with `gtx.Disabled()`. While a dialog is open `Host.Modal()` is true and the shell reads no shortcut (exit checklist step 9).

- [ ] **Step 1: Write the failing tests:** `TestDialogLayout` (1280×800 at 1×: card 560 wide, top at 72, head 12 14 padding with the title in Title style, close button at the right), `TestDialogCloses` (Esc, the close button and a press on the scrim each make `Closed` true once; a press inside doesn't), `TestDialogBlocksTheWindow` (a button behind the scrim isn't clicked and isn't hovered), `TestDialogFitsASmallWindow` (400×300: the card is 376 wide, at most 234 high, the body scrolls with the wheel, the foot is still on screen), `TestTabs` (click the second: `Changed`, `Selected` 1, it has the `Hover` fill), `TestGridIsTwoColumns`.
- [ ] **Step 2 to 4:** run (FAIL), implement, run (PASS).
- [ ] **Step 5: Commit** `git commit -m "Add dialogs, tabs and form rows to the widget kit"`

---

### Task 17: Lists, tables and scrolling

**Files:**
- Create: `internal/desktop/kit/list.go`, `internal/desktop/kit/table.go`, `internal/desktop/kit/scroll.go`, `internal/desktop/kit/list_test.go`

**Interfaces:**
- Produces:

```go
type RowState struct{ Hovered, Selected bool }

// List draws only the rows in view.
type List struct {
	RowH     unit.Dp // every row has this height
	Selected int     // -1: none; drawn with the Hover fill
}
func (l *List) Layout(gtx layout.Context, th *Theme, n int, row func(gtx layout.Context, i int, st RowState) layout.Dimensions) layout.Dimensions
func (l *List) Clicked(gtx layout.Context) (int, bool)
func (l *List) Move(delta, n int)  // the arrow keys: moves Selected and scrolls it into view
func (l *List) ScrollTo(i int)
func (l *List) Hovered() int       // -1: none

type Col struct {
	Title string
	Width unit.Dp // 0: shares what is left
	Right bool    // right-aligned (numbers)
}
type Table struct {
	Cols   []Col
	Header bool
	SortBy int  // column, -1: none
	Desc   bool
	List
}
func (t *Table) Layout(gtx layout.Context, th *Theme, n int, cell func(gtx layout.Context, row, col int, st RowState) layout.Dimensions) layout.Dimensions
func (t *Table) SortClicked(gtx layout.Context) (col int, ok bool)

// Scroll draws the kit's scrollbar for a viewport over content of a known height.
func Scroll(gtx layout.Context, th *Theme, sb *widget.Scrollbar, hovered bool, start, end float32) layout.Dimensions
```

Rows have one height, so the list computes which rows are in view from the scroll offset and lays out those only: a 500-row symbol list or a 5,000-row screener costs the same per frame as 20 rows. A list scrolls by wheel and by dragging its scrollbar.

- [ ] **Step 1: Write the failing tests:** `TestListDrawsOnlyRowsInView` (10,000 rows of 32 dp in 320 dp: the row function runs at most 12 times a frame), `TestListClickAndHover`, `TestListMoveScrolls` (`Move(1, n)` thirty times: `Selected` is 30 and row 30 is inside the viewport), `TestWheelScrollsTheList`, `TestScrollbarShowsOnHover` (no thumb drawn until the pointer is over the list), `TestTableColumns` (widths 0, 80, 64, 18 in 300 dp: the first is 138; numbers end at their column's right padding), `TestTableSortClick`, `TestStickyHeader` (after scrolling the header row is still at the top).
- [ ] **Step 2 to 4:** run (FAIL), implement, run (PASS).
- [ ] **Step 5: Commit** `git commit -m "Add lists and tables that draw only the rows in view"`

---

### Task 17a: TradingView's current colours

**Files:**
- Create: `docs/superpowers/specs/tradingview-ui-measurements.md`, `internal/desktop/theme/measured_test.go`
- Modify: `internal/desktop/theme/theme.go` (the values of `Dark` and `Light`, and the comments that call them app.css's), `internal/desktop/theme/theme_test.go`, `internal/desktop/chart/theme.go` (the chart's own colours: crosshair, its label, the base line, the area's fill), the tests that name a colour (`internal/desktop/chart/{body,legend,render_line,render_pnf,golden}_test.go`, `internal/desktop/kit/{button,textfield_pixels}_test.go`, `internal/desktop/icons/pixels_test.go`), `internal/desktop/chart/testdata/golden/*.png` (all 64, redrawn)

The parity design moves both themes to TradingView's current colours at the end of the widget kit. Today's tokens are the browser UI's (`web/css/app.css`): its dark theme is TradingView's older blue-grey (`#131722`, `#1e222d`), and TradingView's is now a neutral grey. Ruling 1b-I kept the app's palette until the owner decided; the owner has. `web/css/app.css` and today's browser version keep their colours.

**Interfaces:**
- Consumes: `theme.Tokens`, `chart.ThemeFor`.
- Produces: the same names with TradingView's values, and the measurements file every later UI task writes into. A token is added only where two things that share one today have different colours on TradingView; it is named after what it colours, and listed in the task report.

The measurements file starts with: the date, the browser and its version, that the owner's free account was signed in, the window's size and pixel ratio, and how values were read. Then one section per part of the interface, each a table:

```markdown
## Colours

| Token | What on tradingview.com | Read from | Light | Dark |
|---|---|---|---|---|
| Bg | the chart's background | … | #…… | #…… |
```

"Read from" is the custom property's name when TradingView's stylesheet has one for it, the element and the property of its computed style otherwise, and `pixel (x, y) of a screenshot` for what is drawn on the chart's canvas. The file never holds TradingView's artwork, icons or screenshots: numbers and words only.

- [ ] **Step 1: Measure both themes.** In the owner's Chrome through the Playwright tools (`browser_navigate` to `https://www.tradingview.com/chart/`, `browser_resize` to 1280×800, `browser_evaluate` for computed styles, `browser_take_screenshot` for the canvas), once with TradingView's light theme and once with its dark one, switched with the page's own theme switch. For every field of `theme.Tokens` and every colour in `chart/theme.go`, read the counterpart:

  | Ours | On tradingview.com |
  |---|---|
  | `Bg` | the chart's background, and the header's and the bottom bar's if they differ |
  | `Panel`, `Panel2` | a dialog's card; a hovered or raised surface inside it |
  | `Border` | the line under the header, a dialog's inner lines |
  | `Text`, `Muted` | a header button's label; a secondary label (a tooltip's shortcut, the legend's indicator names, axis labels) |
  | `Accent`, `AccentSoft` | a primary button's fill; the selected row of a list |
  | `Up`, `Down` | a rising and a falling candle's body, from the chart settings' swatches |
  | `Hover` | a header button's fill when hovered, and when pressed |
  | `Grid` | the chart's grid lines, from the chart settings' swatch and a pixel of the canvas |
  | `Input` | a text field's fill and border, plain and focused |
  | `Scroll` | a scrollbar's thumb, plain and hovered |
  | `MenuBg` | a menu's card (the design names `#131313` for the dark one; confirm it) and its border, if any |
  | `ToggleOnBg`, `ToggleOnText` | the picked row of the chart-type menu; an active toolbar toggle |
  | `TooltipBg`, `TooltipText` | a tooltip's pill and text |
  | `ShadowAlpha` | the `box-shadow` of a menu and of a dialog |
  | the scrim (45% black) | the layer behind an open dialog |
  | chart: crosshair, its label, base line, area fill, volume bars' opacity, last-price line and label, countdown, axis text | the same things on the canvas, by pixel, and the chart settings' swatches |

  Read each in its plain, hovered, pressed and disabled state where it has them. What can't be read with a free account is written down as such.
- [ ] **Step 2: Write the measurements file** with "Colours" as above, and copy the ledger's `tv-measured.md` (tooltip, menu with icons, toggle switch, bottom bar, range tabs, change-interval box) into sections of the same form, with its date, 2026-12-07.
- [ ] **Step 3: Write the failing test** `TestTokensAreTheMeasuredOnes` in `measured_test.go`: it reads the "Colours" table of the measurements file (`../../../docs/superpowers/specs/tradingview-ui-measurements.md`), and every row whose token is a field of `theme.Tokens` must equal `theme.Light`'s and `theme.Dark`'s value. A row with no value fails. Run `go test ./internal/desktop/theme/`. Expected: FAIL for every colour that changed.
- [ ] **Step 4: Change the tokens** and the chart's own colours. Update the tests that name a colour; `TestThemesHaveEveryToken` keeps its rule that no field is the zero colour.
- [ ] **Step 5: Run** `go test ./internal/desktop/...`. Expected: PASS, with `build/golden/run.sh` failing only on pixels.
- [ ] **Step 6: Redraw the chart's golden images.** Push; the `golden` job fails on the 64 chart images and uploads the new ones in `golden-diff` (1a Ruling R). Look at every one, dark and light, next to tradingview.com in the same theme: background, grid, candles, volume, axis text, the crosshair's label, the last-price label. Commit them; the next run is green. The kit has no golden images until Task 18, which draws them in the new colours.
- [ ] **Step 7: Commit** `git commit -m "Move both themes to TradingView's current colours and record how they were measured"`

---

### Task 18: The gallery and the kit's golden images

**Files:**
- Modify: `internal/desktop/kit/gallery.go`, `cmd/tradecraft-desktop/main.go` (flag `-gallery`)
- Create: `internal/desktop/kit/golden_test.go` (build tag `golden`), `internal/desktop/kit/golden_cases_test.go`, `internal/desktop/kit/testdata/golden/*.png`

**Interfaces:**
- Consumes: every widget above; `goldentest.Render`, `goldentest.Check` (Task 8).
- Produces: `tradecraft-desktop -gallery [-theme light]` opens a window with the gallery and nothing else, for looking at the widgets by hand.

Golden cases, each in dark and light at 1× and 2×, 900×700 dp: `kit-buttons` (every kind, plain, hovered, on, disabled), `kit-fields` (empty with placeholder, filled, focused, big, a two-column form), `kit-menu` (a menu with a header, a ticked item, a picked item and shortcuts, open below a bar button), `kit-flyout` (six rows in two sections with icons and shortcuts, one row's tooltip showing), `kit-dialog` (title, tabs, a form, a foot with Cancel and a primary Ok), `kit-list` (a grouped list with a selected row, and a table with a header and a hovered row), `kit-tips` (a tooltip with a shortcut, one with a second line, three toasts), `kit-icons` (every icon at 14, 18 and 28 dp). 32 files. `TestGoldenFilesAreTheCommittedCases` is copied for this folder.

- [ ] **Step 1: Write** `golden_cases_test.go` and `golden_test.go` (`TestGolden` loops over the cases, puts the gallery page into the named state, renders and calls `goldentest.Check`).
- [ ] **Step 2: Push.** The `golden` job fails for the 32 missing images and uploads them in the `golden-diff` artifact (1a Ruling R).
- [ ] **Step 3: Compare every image, in both themes,** with the same widget on tradingview.com at the same size (overview, "Measuring and comparing"): a header button and its tooltip, the chart-type menu, a dialog with tabs and a form (the chart settings), a list (symbol search's results), a text field plain and focused, a toast if TradingView shows one. For each widget the measurements file has no section for yet, measure it first and add the section. Fix what is off and push again. What stays different goes into the pull request's description with its reason: the font (Inter, where TradingView uses the system's), our own icons, and whatever else is left.
- [ ] **Step 4: Commit the images** from the artifact as the goldens; the next run is green.
- [ ] **Step 5: Commit** `git commit -m "Add the widget gallery and its golden images"`.

---

### Task 18a: The README

**Files:**
- Modify: `README.md` ("How it's built", "Where it's going")

The owner wants the README current before anything merges to `main`.

- [ ] **Step 1: Write.** "How it's built" gains the widget kit (`internal/desktop/kit`, `icons`), that its sizes and colours are measured on tradingview.com and kept in `docs/superpowers/specs/tradingview-ui-measurements.md`, and `go run ./cmd/tradecraft-desktop -gallery` to look at the widgets. "Where it's going" marks the kit as built.
- [ ] **Step 2: Run** `go run ./cmd/tradecraft-desktop -gallery` and `-gallery -theme light` once each to see that the command in the README works. Expected: a window with the gallery.
- [ ] **Step 3: Commit** `git commit -m "README: the widget kit and where its measurements are"`, and open the pull request into `desktop/stage-1b-1-state`. The description shows the 8 dark 2× images and the list of differences from TradingView that stay.
