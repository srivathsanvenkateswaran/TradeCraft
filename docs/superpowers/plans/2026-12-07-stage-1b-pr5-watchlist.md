# Stage 1b, PR 5: Watchlist Panel Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add TradingView's right-hand panel with the watchlist: lists, adding and removing symbols, opening a symbol on the chart, prices that update, reordering by dragging, and a width the user sets.

**Architecture:** The list operations are plain functions over `state.Ordered[[]string]` in `internal/desktop/watch`, ported from `web/js/watchlist.js` with its Node tests. The panel in `internal/desktop/shell` draws them with the kit's `Table` and writes every change through `shell.State`, so a symbol added in another window appears here and the reverse. Quotes come from `shell.Data.Quotes` on a goroutine every 5 s while the panel is open. Nothing here is native: the panel is the same in the browser.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3`, the kit, `internal/state`.

**Spec:** parity design "Exactly like TradingView"; desktop design "Stages / 1b" (watchlist panel; exit steps 5 and 7), "`internal/state`" (panel sizes); `docs/superpowers/specs/tradingview-ui-measurements.md`. For behaviour that the saved state depends on: `web/js/panels.js` lines 207 to 425 (`initPanels`, `renderWatchlist`, `drawRows`, `refreshQuotes`), `web/js/watchlist.js`, `web/js/resize.js`, `web/js/api.js` (`fmtPrice`, `fmtPct`, `ticker`, `exchange`), `quant-terminal/test/watchlist.test.js` and `resize.test.js`. Overview: `2026-12-07-stage-1b-overview.md`.

## Global Constraints

The overview's Global Constraints and its "Measuring and comparing" section apply. For this PR in particular:

- Branch `desktop/stage-1b-5-watchlist`, cut from `desktop/stage-1b-4-live`. It needs PR 3; of PR 4 it uses only `Shell.price`, so it can be built beside PR 4 and PR 6 (it shares no file with PR 6 except `shell/layout.go` and `shell/view.go`, each a few lines).
- The shell's import rule (PR 3) holds: `internal/desktop/watch` imports `internal/state` and the standard library, and `build/wasm-imports.sh` stays silent.
- The state is changed only through `Shell.change` or `State.Update`. Defaults are shown without being written: a state with no `watchlists` shows the default list and stays without the key until the user changes a list.
- Quotes are fetched only while the panel is open, and a frame is asked for only when a value on screen changed.
- A value marked (browser) is today's browser UI's and holds until the task's first step has measured TradingView's.
- Tasks 32, 34 and 35 suit a UI-focused implementer.

## Review Focus

- **A symbol that has no quote** (delisted, a typo kept in the list, offline). Expected: its row shows a dash for price and change, the other rows keep updating, and nothing is logged every 5 s. Test: Task 35 `TestRowsWithoutAQuote`.
- **A price that gets a digit longer while it ticks.** Expected: the columns don't move. Test: Task 34 `TestPriceColumnsKeepTheirWidth`.

---

### Task 32: The side panel, its rail and its width

**Files:**
- Create: `internal/desktop/kit/resizer.go`, `internal/desktop/kit/resizer_test.go`, `internal/desktop/shell/side.go`, `internal/desktop/shell/side_test.go`, `internal/desktop/icons/src/watchlist.svg` (ours)
- Modify: `internal/desktop/shell/layout.go`, `internal/desktop/shell/metrics.go`, `internal/desktop/shell/prefs.go` (uses `SideW` and `SideOpen`), `internal/desktop/icons/icons_gen.go`

**Interfaces:**
- Consumes: `kit.Button` (Bar, icon only, `On`), `kit.Tip`; `Prefs`.
- Produces:

```go
// package kit
type Limits struct{ Min, KeepRest, Fallback int } // dp
func ClampSize(size, available int, l Limits) int  // resize.js clampSize

// Resizer is the strip on a panel's edge that sets the panel's size.
type Resizer struct {
	Vertical bool // the strip is on the panel's top edge (a bottom panel); false: on its left edge (a side panel)
	Limits   Limits
}
func (r *Resizer) Layout(gtx layout.Context, th *Theme, size, available int) (newSize int, changed, released bool)

// package shell
var sideLimits = kit.Limits{Min: 220, KeepRest: 360, Fallback: 300} // (browser) resize.js LIMITS.side, until measured
```

TradingView has a rail of icon buttons at the window's right edge, and the panel a button opens sits between the rail and the chart. 1b builds the rail with one button, Watchlist, which opens and closes the panel (`Prefs.SideOpen`; open when absent). The rail's other buttons (alerts, news, and the rest) come with their panels in stage 4. The panel has a 1 dp `Border` line on its left; its head and body are Task 34's.

The strip that resizes the panel is on its left edge; the cursor over it is the column-resize one. Dragging it left makes the panel wider. `ClampSize` is `round(min(max(Min, available − KeepRest), max(Min, size)))`. A double click sets `Fallback`. The width is saved in the preferences when the drag ends, and clamped again when the window's width changes. The chart gets the rest.

- [ ] **Step 1: Measure** on tradingview.com, both themes, at 1280×800: the rail's width, its buttons (size, icon size, states, the open panel's button, tooltip and shortcut), the line between rail and panel; the panel's width when first opened, its least and greatest width when dragged, what a double click on its edge does; the strip (width, cursor, what shows on hover and while dragging); what happens to the panel when the window gets narrow. Under "Right panel".
- [ ] **Step 2: Write the failing tests:** `TestClampSize` (the cases of `quant-terminal/test/resize.test.js`, read from that file, with the measured limits: a size inside the range is kept; under the least is the least; a wide window caps at the greatest; a window too narrow to keep the chart's share gives the least), `TestDragResizes` (drag the strip 40 dp left: 40 dp wider; `released` on the release only), `TestDoubleClickResets`, `TestSidePanelLayout` (1280 wide: rail, panel and chart have the measured widths and add up to 1280), `TestRailButtonTogglesThePanel` (click it: the chart is 1280 less the rail wide, `SideOpen` is false in the preferences; again: back), `TestWidthIsRemembered` (drag, `Close`, a new shell: the same width), `TestNarrowWindowShrinksThePanel`.
- [ ] **Step 3: Run** `go test ./internal/desktop/kit/ ./internal/desktop/shell/ -run 'Clamp|Resize|DoubleClick|SidePanel|Rail|Width|NarrowWindowShrinks'` (FAIL), implement, run (PASS).
- [ ] **Step 4: Commit** `git commit -m "Add the right-hand rail and a side panel with a width the user can drag"`

---

### Task 33: Watchlist operations

**Files:**
- Create: `internal/desktop/watch/watch.go`, `internal/desktop/watch/format.go`, `internal/desktop/watch/watch_test.go`, `internal/desktop/watch/format_test.go`

No Gio and no screen, so no measuring step. Can be built at any time after PR 1.

**Interfaces:**
- Consumes: `state.State`, `state.Ordered`, `state.NewOrdered`.
- Produces:

```go
package watch

func Default() *state.Ordered[[]string]               // today's DEFAULT_WATCHLISTS, a new copy each call
func Lists(s *state.State) *state.Ordered[[]string]   // the state's lists, or the default when it has none (a copy; not put into s)
func Active(s *state.State) string                    // activeWatchlist, or "Main"
func Shown(l *state.Ordered[[]string], active string, showAll bool) []string // shownLists: every name, or the active one, or the first when active isn't a list
func Move(l *state.Ordered[[]string], from, sym, to, before string) bool     // moveSymbol; before "" puts it last
func Add(l *state.Ordered[[]string], list, sym string) bool                  // false when it is there already
func Remove(l *state.Ordered[[]string], list, sym string)
func NewList(l *state.Ordered[[]string], name string) bool                   // false for "" and for a name that exists
func RenameList(l *state.Ordered[[]string], name, to string) bool            // false for "" and for a name that exists; the list keeps its place
func DeleteList(l *state.Ordered[[]string], name string) (next string, ok bool) // not the last list; next is the first list left

func FormatPrice(v float64) string  // api.js fmtPrice
func FormatChange(v float64) string // an absolute change with fmtPrice's decimals and a sign: "+12.50", "-0.0031"
func FormatPct(v float64) string    // api.js fmtPct: "+1.23%", "-0.50%"
func Exchange(id string) string     // the part before the first colon
```

The default is `DEFAULT_WATCHLISTS`: `Main` with `BINANCE:BTCUSDT`, `BINANCE:ETHUSDT`, `BINANCE:SOLUSDT`, `US:AAPL`, `US:NVDA`, `US:SPY`, `US:QQQ`, `FX:EURUSD`. `RenameList` uses `state.Ordered.Rename`, which PR 1 built.

`FormatPrice`: a dash (`—`) for NaN and infinities; from 1,000,000 up, `fmtNum` (`1.23M`, `4.56B`, `7.89T`); otherwise at most 2 decimals from 100 up, 4 from 1, 6 from 0.01 and 8 below, at least 2, with a comma for thousands and a point for decimals, as the chart's axis has them. TradingView prints a symbol's price with the decimals of its tick size, which TradeCraft's data sources don't give; Task 34 lists that difference.

- [ ] **Step 1: Write the failing tests:** port every case of `quant-terminal/test/watchlist.test.js` (reorder within a list, drop at the end, move to another list without a duplicate, a move onto itself is false, an unknown list is false, `shownLists` in its three modes); `TestListsDefaultIsNotWritten` (`Lists` of an empty state has `Main` with 8 symbols and the state's `Watchlists` is still nil), `TestAddRemove`, `TestNewList` (`""` and an existing name are false; a new one is last), `TestRenameList` (the list keeps its place and its symbols; onto an existing name: false), `TestDeleteList` (the only list: not ok; the active one of two: `next` is the other), `TestFormatPrice` (`67000.5` is `67,000.50`; `1.23456` is `1.2346`; `0.012345678` is `0.012346`; `0.00001234` is `0.00001234`; `1234567` is `1.23M`; NaN is `—`), `TestFormatChange`, `TestFormatPct`.
- [ ] **Step 2: Run** `go test ./internal/desktop/watch/` (FAIL), implement, run (PASS). Add `./internal/desktop/watch` to the workflow's check for Gio imports.
- [ ] **Step 3: Commit** `git commit -m "Port the watchlist operations and the price formats"`

---

### Task 34: The watchlist panel

**Files:**
- Create: `internal/desktop/shell/watchlist.go`, `internal/desktop/shell/watchlist_test.go`
- Modify: `internal/desktop/shell/view.go` (the view gains the lists, the active list and `showAll`), `internal/desktop/shell/side.go`, `internal/desktop/kit/table.go` and `list.go` (a marked row, headings that stay, see below), their tests

**Interfaces:**
- Consumes: `watch.*` (Task 33); `kit.Menu` (hung from the head's button with `Menu.Open(th.Host, &button)`), `kit.Button` (Bar, Ghost), `kit.Table`, `kit.Dialog`, `kit.TextField`; `openSearch` with a `pick` function (Task 26); `Data.Resolve`; `setSymbol`; `icons.Close`, `icons.Plus`, `icons.ChevronDown`.
- Produces, in `kit` (PR 2's Task 17 report says the table lacks both):

```go
// List gains
Marked int // a row with the AccentSoft fill (the chart's symbol), -1: none
// and headings that stay at the top while their rows scroll under them:
func (l *List) LayoutSections(gtx layout.Context, th *Theme, sections []Section, row func(gtx layout.Context, section, i int, st RowState) layout.Dimensions) layout.Dimensions
type Section struct {
	Rows int
	Head layout.Widget // drawn at the section's top, and at the list's top while the section's rows are under it
}
```

TradingView's watchlist is the reference. From top to bottom:

- **Head:** a button with the list's name and a chevron, which opens a menu, and at the right a `+` button with the tooltip `Add symbol`. The menu lists every list with the current one picked, then a line, then `Create new list…`, `Rename…`, `Delete list` and, as TradeCraft's own entry, `All lists`, ticked while it is on. TradingView's other entries (sections, import and export, sharing, alerts on the list) aren't shown: import and export are stage 4, the rest later or never.
- **Column titles:** `Symbol`, `Last`, `Chg`, `Chg%`. A click on a title sorts the rows by that column, a second click reverses it, a third returns to the list's own order, if Step 1 finds TradingView doing the same. The sorting is the panel's, never written to the state.
- **Rows:** the ticker, then the last price, the day's change as a number and in percent, right-aligned, the two changes in `Up` or `Down`; a remove button (`icons.Close`, Ghost) that shows while the row is hovered. The row of the chart's symbol is `Marked`. TradingView shows each symbol's logo before the ticker; TradeCraft has no logos, so the row starts with the ticker (a listed difference).
- **With `All lists`:** each list is a section whose head has the list's name and its count and stays at the top while its rows scroll under it. The active list's head is in `Accent`. A click on a head makes that list the active one. An empty list says `Empty. Drag a symbol here.`; with one list shown an empty one says `Empty list. Add a symbol with +.` This view has no counterpart on TradingView, which shows one list at a time; it stays because today's browser version has it and the state has its key (`watchlistShowAll`).

What each control does:

| Control | Does |
|---|---|
| A list in the menu | `watchlistShowAll` false and `activeWatchlist` that name |
| `All lists` | flips `watchlistShowAll` |
| `Create new list…` | A dialog `Create new list` with one field and the buttons `Cancel` and `Create`. `Create` is disabled for an empty or existing name. It adds the list and makes it active |
| `Rename…` | The same dialog with the list's name selected in the field and the button `Rename`; `watch.RenameList`, and `activeWatchlist` follows |
| `Delete list` | With one list left: the toast `Keep at least one list.` Otherwise a dialog `Delete the list "<name>"?` with `Cancel` and a danger button `Delete` |
| `+` | `openSearch("Add symbol", "", pick)`, where `pick` adds the chosen symbol to the active list and leaves the dialog open for the next, if Step 1 finds TradingView's dialog staying open. A raw text with no result goes through `Data.Resolve` on a goroutine first; an error is an error toast with its text |
| A row | `setSymbol` |
| A row's remove button | `watch.Remove` from the row's list |

The browser UI's inline `Add symbol` field isn't built: TradingView adds through symbol search.

A price mustn't move its neighbours when it gets a digit longer. To be pinned down in this task: whether Gio's shaper can switch Inter's tabular figures on (the browser UI uses `tabular-nums`). If it can, the three number columns use them; if not, each column is as wide as the widest value shown in it plus the measured padding and its cells are right-aligned, and the report says so.

A change that comes from another window (the state's subscription, Task 22) redraws the panel in the next frame.

- [ ] **Step 1: Measure** TradingView's watchlist, both themes: the head (height, the name button, the chevron, the `+` button, their states and tooltips); the menu's entries, order and lines; the column titles (text, size, colour, the sort arrow, what clicks do and whether the order is kept after a reload); a row (height, padding, column widths and gaps, text sizes and weights, the colours of price and changes, hovered, selected, the remove button's place and size); how a price that changes is shown (TradingView colours the changed digits for a moment: colours and duration); the dialogs for a new list, a rename and a delete (wording of titles and buttons, sizes); whether the Add symbol dialog stays open after a pick. Under "Watchlist".
- [ ] **Step 2: Write the failing tests:** kit: `TestMarkedRow` (its fill is `AccentSoft`), `TestSectionHeadsStay` (scrolled into the second section: its head is at the list's top, the first one's is gone); shell: `TestPanelShowsTheStatesLists` (two lists from `browser-full.json`: the menu's entries, the rows of the active list in order), `TestDefaultListIsShownButNotSaved`, `TestSwitchingLists` (pick the second: `activeWatchlist` and `watchlistShowAll: false` in the state; `All lists`: `watchlistShowAll: true` and both heads are drawn), `TestAddASymbol` (click `+`, type `eth`, pick the first result: the active list ends with `BINANCE:ETHUSDT`; picking it again adds nothing), `TestAddARawSymbol` (no results, Enter: `fakeData.Resolve` got the text, and its id is added), `TestAddFails` (the fake fails: an error toast and no change), `TestOpenASymbol` (click a row: the state's symbol, a load), `TestRemoveASymbol` (hover a row, click its button), `TestCurrentRowIsMarked`, `TestNewListDialog`, `TestRenameListDialog`, `TestDeleteListDialog` (confirm: the list is gone and the first one left is active; with one list: the toast and no dialog), `TestSortByAColumn` (as measured; the state's list keeps its order), `TestPriceColumnsKeepTheirWidth` (a price going from `9.99` to `10.00` and from `99,999.00` to `100,000.00` moves no column edge), `TestABrowserChangeShowsUp` (`Store.Patch("http", {"watchlists":…})` with one more symbol: the row is there in the next frame; this is exit step 7), `TestKeysDontLeakFromTheDialogs` (typing `e` in the new-list field doesn't open symbol search), `TestWatchlistSizes` (the measured ones at 1× and 2×).
- [ ] **Step 3: Run** `go test ./internal/desktop/kit/ ./internal/desktop/shell/ -run 'Marked|SectionHeads|Panel|DefaultList|Switching|Add|Open|Remove|CurrentRow|NewList|RenameList|DeleteList|Sort|PriceColumns|BrowserChangeShows|KeysDontLeak|WatchlistSizes'` (FAIL), implement, run (PASS).
- [ ] **Step 4: Commit** `git commit -m "Add the watchlist panel: lists, symbols, and opening one on the chart"`

---

### Task 35: Prices, and reordering by dragging

**Files:**
- Create: `internal/desktop/shell/quotes.go`, `internal/desktop/shell/quotes_test.go`, `internal/desktop/shell/wldrag.go`, `internal/desktop/shell/wldrag_test.go`
- Modify: `internal/desktop/shell/watchlist.go`, `internal/desktop/shell/golden_cases_test.go` and `testdata/golden/` (new cases)

**Interfaces:**
- Consumes: `Data.Quotes`; `Shell.price` (PR 4, Task 31); `watch.Move`, `watch.FormatPrice`, `watch.FormatChange`, `watch.FormatPct`.

**Quotes.** While the panel is open, a goroutine asks `Data.Quotes` for the shown symbols every 5 s and once right away when the panel opens or the shown symbols change. A row's price is `Shell.price(symbol)` when a chart feed has one, else the quote's; its percent change is the quote's `ChangePct`, and its absolute change is `price − price / (1 + ChangePct / 100)`. A symbol without a quote, or whose quote has an error, shows `—` in the three columns. The goroutine calls `Wake` only when a value it got differs from what is shown. It stops when the panel closes and when the shell closes. A price that changed is shown as Task 34 measured it (the changed digits in `Up` or `Down` for the measured time), which costs one timed frame at its end.

**Dragging.** A press on a row followed by a move of more than the measured distance (4 dp in the browser UI) starts a drag; a press and release without it is a click. While dragging, the row and the place it would go are shown as Step 1 finds them on TradingView. Releasing calls `watch.Move` and writes the lists. Esc, or a release outside the rows, drops nothing. In `All lists`, a drop on a list's head or on an empty list moves the symbol to that list's end.

Golden cases added to the shell's set, dark and light at 1× and 2× (8 files): `shell-watchlist` (one list, a hovered row, the current symbol's row) and `shell-watchlist-all` (`All lists` with two lists, one row being dragged over another).

- [ ] **Step 1: Measure** on tradingview.com, both themes: how far the pointer moves before a drag starts, how the dragged row and the drop place look, the cursor, what Esc does. Under "Watchlist, dragging".
- [ ] **Step 2: Write the failing tests:** `TestQuotesFillTheRows` (the fake's price, change and percent, formatted, `Up` or `Down`), `TestQuotesAskOnlyForShownSymbols`, `TestQuotesEveryFiveSeconds` (with a fake ticker: one request per tick; none after the panel is closed), `TestUnchangedQuotesAskForNoFrame`, `TestAChangedPriceFlashesOnce` (one timed frame at the measured time, none after it), `TestRowsWithoutAQuote` (one symbol missing from the reply and one with an error: `—` in the three columns, the others filled), `TestTheChartsFeedPriceWins`, `TestDragReordersWithinAList` (drag the fourth row onto the top half of the first: `["D","A","B","C"]` in the state), `TestDragToAnotherList` (in `All lists`, onto the second list's head: moved to its end, no duplicate), `TestAShortPressIsAClick`, `TestEscCancelsADrag`, `TestDropMarks` (the mark's place for the top and the bottom half).
- [ ] **Step 3: Run** `go test -race ./internal/desktop/shell/ -run 'Quotes|Flashes|RowsWithout|FeedPrice|Drag|ShortPress|EscCancelsADrag|DropMarks'` (FAIL), implement, run (PASS).
- [ ] **Step 4: Goldens:** push, take the 8 images from the artifact, commit them.
- [ ] **Step 5: Compare** the panel with TradingView's watchlist holding the same eight symbols, both themes, at 1280×800: the head, the titles, the rows, the menu, the three dialogs, a drag. Fix what differs; list what stays (no logos, the price's decimals, `All lists`) in the pull request with its reason.
- [ ] **Step 6: Commit** `git commit -m "Show prices in the watchlist and reorder it by dragging"`

---

### Task 35a: The README

**Files:**
- Modify: `README.md` ("What's in it", "Where it's going")

- [ ] **Step 1: Write.** "What's in it" says what the desktop app's watchlist does and that its lists are the ones the browser version shows, changed in one and seen in the other. "Where it's going" marks the watchlist as done.
- [ ] **Step 2: Commit** `git commit -m "README: the desktop app's watchlist"`, then open the pull request into `desktop/stage-1b-4-live`. Exit steps 5 and 7 are ready for the owner.
