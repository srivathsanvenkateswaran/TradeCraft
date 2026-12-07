# Stage 1b, PR 5: Watchlist Panel Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add the side panel with the watchlist: lists, adding and removing symbols, opening a symbol on the chart, prices that update, reordering by dragging, and a width the user sets.

**Architecture:** The list operations are plain functions over `state.Ordered[[]string]` in `internal/desktop/watch`, ported from `web/js/watchlist.js` with its Node tests. The panel in `internal/desktop/shell` draws them with the kit's `Table` and writes every change through `Store.Update`, so a symbol added in the browser appears in the window and the reverse. Quotes come from `Data.Quotes` on a goroutine every 5 s while the panel is open.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3`, the kit, `internal/state`, `internal/providers`.

**Spec:** design "Stages / 1b" (watchlist panel; exit steps 5 and 7), "`internal/state`" (panel sizes in `desktop.json`); `web/js/panels.js` lines 207 to 425 (`initPanels`, `renderWatchlist`, `drawRows`, `refreshQuotes`), `web/js/watchlist.js`, `web/js/resize.js`, `web/js/api.js` (`fmtPrice`, `fmtPct`, `ticker`, `exchange`), `web/css/app.css` (`.side`, `.tabs`, `.wl-*`, `.resize-*`), `quant-terminal/test/watchlist.test.js` and `resize.test.js`. Overview: `2026-12-07-stage-1b-overview.md`.

## Global Constraints

The overview's Global Constraints apply. For this PR in particular:

- Branch `desktop/stage-1b-5-watchlist`, cut from `desktop/stage-1b-4-live`. It needs PR 3; of PR 4 it uses only `Shell.price`, so it can be built beside PR 4 and PR 6 (it shares no file with PR 6 except `shell/layout.go` and `shell/view.go`, each a few lines).
- The state is changed only through `Shell.change` or `Store.Update`. Defaults are shown without being written: a state with no `watchlists` shows the browser's default list and stays without the key until the user changes a list.
- Quotes are fetched only while the panel is open, and a frame is asked for only when a value on screen changed.
- Tasks 34 and 35 suit a UI-focused implementer.

## Review Focus

- **A symbol that has no quote** (delisted, a typo kept in the list, offline). Expected: its row shows a dash for price and change, the other rows keep updating, and nothing is logged every 5 s. Test: Task 35 `TestRowsWithoutAQuote`.

---

### Task 32: The side panel and its width

**Files:**
- Create: `internal/desktop/kit/resizer.go`, `internal/desktop/kit/resizer_test.go`, `internal/desktop/shell/side.go`, `internal/desktop/shell/side_test.go`
- Modify: `internal/desktop/shell/layout.go`, `internal/desktop/shell/prefs.go` (uses `SideW`)

**Interfaces:**
- Consumes: `kit.Tabs`; `Prefs`.
- Produces:

```go
// package kit
type Limits struct{ Min, KeepRest, Fallback int } // dp
func ClampSize(size, available int, l Limits) int  // resize.js clampSize

// Resizer is the 6 dp strip on a panel's edge that sets the panel's size.
type Resizer struct {
	Vertical bool // the strip is on the panel's top edge (a bottom panel); false: on its left edge (a side panel)
	Limits   Limits
}
func (r *Resizer) Layout(gtx layout.Context, th *Theme, size, available int) (newSize int, changed, released bool)

// package shell
var sideLimits = kit.Limits{Min: 220, KeepRest: 360, Fallback: 300} // resize.js LIMITS.side
```

The panel is at the chart's right: `Bg` fill, a 1 dp `Border` line on its left, the tab bar on top with the one tab `Watchlist`, the tab's body under it. The browser's Alerts, Calendar and News tabs are stage 4 and are not shown. The strip is centred on the panel's left edge, 6 dp wide; the cursor over it is the column-resize one; while hovered or dragged it is filled with `rgba(41,98,255,0.45)`. Dragging it left makes the panel wider. `ClampSize` is `round(min(max(Min, available − KeepRest), max(Min, size)))`. A double click sets `Fallback`. The width is written to `desktop.json` when the drag ends, and clamped again when the window's width changes. The chart gets the rest.

- [ ] **Step 1: Write the failing tests:** `TestClampSize` (the cases of `quant-terminal/test/resize.test.js`, read from that file, with the side limits: a size inside the range is kept; under 220 is 220; a 1000 dp window caps at 640; a window too narrow to keep 360 for the chart gives 220), `TestDragResizes` (drag the strip 40 dp left: 340; `released` on the release only), `TestDoubleClickResets`, `TestSidePanelLayout` (1280 wide: the chart is 980 wide, the panel 300, the tab bar 38 high), `TestWidthIsRemembered` (drag, `Close`, a new shell: the same width), `TestNarrowWindowShrinksThePanel`.
- [ ] **Step 2 to 4:** run `go test ./internal/desktop/kit/ ./internal/desktop/shell/ -run 'Clamp|Resize|DoubleClick|SidePanel|Width|NarrowWindowShrinks'` (FAIL), implement, run (PASS).
- [ ] **Step 5: Commit** `git commit -m "Add the side panel with a width the user can drag"`

---

### Task 33: Watchlist operations

**Files:**
- Create: `internal/desktop/watch/watch.go`, `internal/desktop/watch/format.go`, `internal/desktop/watch/watch_test.go`, `internal/desktop/watch/format_test.go`

No Gio. Can be built at any time after PR 1.

**Interfaces:**
- Consumes: `state.State`, `state.Ordered`, `state.NewOrdered`.
- Produces:

```go
package watch

func Default() *state.Ordered[[]string]               // the browser's DEFAULT_WATCHLISTS, a new copy each call
func Lists(s *state.State) *state.Ordered[[]string]   // the state's lists, or the default when it has none (a copy; not put into s)
func Active(s *state.State) string                    // activeWatchlist, or "Main"
func Shown(l *state.Ordered[[]string], active string, showAll bool) []string // shownLists: every name, or the active one, or the first when active isn't a list
func Move(l *state.Ordered[[]string], from, sym, to, before string) bool     // moveSymbol; before "" puts it last
func Add(l *state.Ordered[[]string], list, sym string) bool                  // false when it is there already
func Remove(l *state.Ordered[[]string], list, sym string)
func NewList(l *state.Ordered[[]string], name string) bool                   // false for "" and for a name that exists
func DeleteList(l *state.Ordered[[]string], name string) (next string, ok bool) // not the last list; next is the first list left

func FormatPrice(v float64) string // api.js fmtPrice
func FormatPct(v float64) string   // api.js fmtPct: "+1.23%", "-0.50%"
func Exchange(id string) string    // the part before the first colon
```

The default is the browser's `DEFAULT_WATCHLISTS`: `Main` with `BINANCE:BTCUSDT`, `BINANCE:ETHUSDT`, `BINANCE:SOLUSDT`, `US:AAPL`, `US:NVDA`, `US:SPY`, `US:QQQ`, `FX:EURUSD`.

`FormatPrice`: a dash (`—`) for NaN and infinities; from 1,000,000 up, `fmtNum` (`1.23M`, `4.56B`, `7.89T`); otherwise at most 2 decimals from 100 up, 4 from 1, 6 from 0.01 and 8 below, at least 2, with thousands separators. The browser formats with the system's locale; the desktop uses a comma for thousands and a point for decimals, as the chart's axis does.

- [ ] **Step 1: Write the failing tests:** port every case of `quant-terminal/test/watchlist.test.js` (reorder within a list, drop at the end, move to another list without a duplicate, a move onto itself is false, an unknown list is false, `shownLists` in its three modes); `TestListsDefaultIsNotWritten` (`Lists` of an empty state has `Main` with 8 symbols and the state's `Watchlists` is still nil), `TestAddRemove`, `TestNewList` (`""` and an existing name are false; a new one is last), `TestDeleteList` (the only list: not ok; the active one of two: `next` is the other), `TestFormatPrice` (`67000.5` is `67,000.50`; `1.23456` is `1.2346`; `0.012345678` is `0.012346`; `0.00001234` is `0.00001234`; `1234567` is `1.23M`; NaN is `—`), `TestFormatPct`.
- [ ] **Step 2 to 4:** run `go test ./internal/desktop/watch/` (FAIL), implement, run (PASS). Add `./internal/desktop/watch` to the workflow's check for Gio imports.
- [ ] **Step 5: Commit** `git commit -m "Port the watchlist operations and the price formats from the browser UI"`

---

### Task 34: The watchlist panel

**Files:**
- Create: `internal/desktop/shell/watchlist.go`, `internal/desktop/shell/watchlist_test.go`
- Modify: `internal/desktop/shell/view.go` (the view gains the lists, the active list and `showAll`), `internal/desktop/shell/side.go`

**Interfaces:**
- Consumes: `watch.*` (Task 33); `kit.Select`, `kit.Button` (Small, Ghost), `kit.TextField`, `kit.Table`, `kit.Dialog`; `Data.Resolve`; `setSymbol`; `icons.Close`.

From top to bottom, with `app.css`'s sizes:

- **Head** (`.wl-head`: padding 8, gap 6, a 1 dp `Border` line below): a `Select` that takes the free width, with `All lists` and then each list's name; a small button `+ List` (tooltip `New list`); a small button `Delete` (tooltip `Delete this list`).
- **Add field** (padding 8): a text field as wide as the panel, placeholder `Add symbol to <active list> (Enter)`.
- **Rows** (`.wl-row`: padding 6 10, columns free, auto, 64 dp and 18 dp with a gap of 8): the ticker in SemiBold with the exchange after it in Tiny `Muted`; the price, right-aligned; the day's change in percent, right-aligned in `Up` or `Down`; a remove button (`icons.Close`, 14 dp, Ghost) that shows while the row is hovered. A hovered row has the `Hover` fill; the row of the chart's symbol has `AccentSoft`.
- With `All lists`, each list has a head row above its symbols (`.wl-list-head`: padding 6 10, Tiny SemiBold upper case with 0.04 em letter spacing, `Panel` fill, a 1 dp `Border` line below, the list's name and its count in `Muted`), which stays at the top while its list scrolls under it. The active list's head is in `Accent`. An empty list says `Empty. Drag a symbol here.`; with one list shown an empty one says `Empty list. Add a symbol above.`

What each control does (the browser's behaviour unless said):

| Control | Does |
|---|---|
| Select | `All lists`: `watchlistShowAll` true. A name: `watchlistShowAll` false and `activeWatchlist` that name |
| `+ List` | A dialog `New list` with one field `Name for the new list` and the buttons `Cancel` and `Create`. `Create` is disabled for an empty or existing name. It adds the list and makes it active. The browser uses `prompt()` |
| `Delete` | With one list left: the toast `Keep at least one list.` Otherwise a dialog `Delete the list "<name>"?` with `Cancel` and a danger button `Delete`. The browser uses `confirm()` |
| Add field, Enter | `Data.Resolve` on a goroutine; then `watch.Add` to the active list of the resolved id, and the field is emptied. An error is an error toast with its text |
| A list's head row | Makes that list the active one |
| A row | `setSymbol` |
| A row's remove button | `watch.Remove` from the row's list |

A change that comes from the browser (the store's subscription, Task 22) redraws the panel in the next frame.

- [ ] **Step 1: Write the failing tests:** `TestPanelShowsTheStatesLists` (two lists from `browser-full.json`: the select's options, the rows of the active list in order), `TestDefaultListIsShownButNotSaved`, `TestSwitchingLists` (pick the second: `activeWatchlist` and `watchlistShowAll: false` in the state; pick `All lists`: `watchlistShowAll: true` and both heads are drawn), `TestAddASymbol` (type `eth`, Enter: `fakeData.Resolve` got `eth`; the active list ends with `BINANCE:ETHUSDT`; the field is empty; a second Enter with the same symbol adds nothing), `TestAddFails` (the fake fails: an error toast and no change), `TestOpenASymbol` (click a row: the state's symbol, a load), `TestRemoveASymbol` (hover a row, click its button), `TestCurrentRowIsMarked`, `TestNewListDialog`, `TestDeleteListDialog` (confirm: the list is gone and the first one left is active; with one list: the toast and no dialog), `TestABrowserChangeShowsUp` (`Store.Patch("http", {"watchlists":…})` with one more symbol: the row is there in the next frame; this is exit step 7), `TestKeysDontLeakFromTheAddField` (typing `e` in the field doesn't open symbol search).
- [ ] **Step 2 to 4:** run `go test ./internal/desktop/shell/ -run 'Panel|DefaultList|Switching|Add|Open|Remove|CurrentRow|NewList|DeleteList|BrowserChangeShows|KeysDontLeak'` (FAIL), implement, run (PASS).
- [ ] **Step 5: Commit** `git commit -m "Add the watchlist panel: lists, symbols, and opening one on the chart"`

---

### Task 35: Prices, and reordering by dragging

**Files:**
- Create: `internal/desktop/shell/quotes.go`, `internal/desktop/shell/quotes_test.go`, `internal/desktop/shell/wldrag.go`, `internal/desktop/shell/wldrag_test.go`
- Modify: `internal/desktop/shell/watchlist.go`, `internal/desktop/shell/golden_cases_test.go` and `testdata/golden/` (new cases)

**Interfaces:**
- Consumes: `Data.Quotes`; `Shell.price` (PR 4, Task 31); `watch.Move`, `watch.FormatPrice`, `watch.FormatPct`.

**Quotes.** While the panel is open, a goroutine asks `Data.Quotes` for the shown symbols every 5 s (the browser's period) and once right away when the panel opens or the shown symbols change. A row's price is `Shell.price(symbol)` when a chart feed has one, else the quote's; its change is the quote's `ChangePct`. A symbol without a quote, or whose quote has an error, shows `—` in both columns. The goroutine calls `Wake` only when a price or change it got differs from what is shown. It stops when the panel closes and when the shell closes.

**Dragging.** A press on a row followed by a move of more than 4 dp starts a drag; a press and release without it is a click. While dragging, the row is drawn at 40% opacity and the place it would go is marked as the browser marks it: a 2 dp `Accent` line at the top or bottom edge of the row under the pointer (top half: before it; bottom half: after it), or the whole list section in `AccentSoft` when the pointer is over a list's head or an empty list in `All lists`. Releasing calls `watch.Move` and writes the lists. Esc, or a release outside the rows, drops nothing.

Golden cases added to the shell's set, dark and light at 1× and 2× (8 files): `shell-watchlist` (one list, a hovered row, the current symbol's row) and `shell-watchlist-all` (`All lists` with two lists, one row being dragged over another).

- [ ] **Step 1: Write the failing tests:** `TestQuotesFillTheRows` (the fake's price and change, formatted, `Up` or `Down`), `TestQuotesAskOnlyForShownSymbols`, `TestQuotesEveryFiveSeconds` (with a fake ticker: one request per tick; none after the panel is closed), `TestUnchangedQuotesAskForNoFrame`, `TestRowsWithoutAQuote` (one symbol missing from the reply and one with an error: `—` in both columns, the others filled), `TestTheChartsFeedPriceWins`, `TestDragReordersWithinAList` (drag the fourth row onto the top half of the first: `["D","A","B","C"]` in the state), `TestDragToAnotherList` (in `All lists`, onto the second list's head: moved to its end, no duplicate), `TestAShortPressIsAClick`, `TestEscCancelsADrag`, `TestDropMarks` (the line's place for the top and the bottom half).
- [ ] **Step 2 to 4:** run `go test -race ./internal/desktop/shell/ -run 'Quotes|RowsWithout|FeedPrice|Drag|ShortPress|EscCancelsADrag|DropMarks'` (FAIL), implement, run (PASS).
- [ ] **Step 5: Goldens:** push, take the 8 images from the artifact, compare with the browser's watchlist at the same width, commit them.
- [ ] **Step 6: Commit** `git commit -m "Show prices in the watchlist and reorder it by dragging"`, then open the pull request into `desktop/stage-1b-4-live`. Exit steps 5 and 7 are ready for the owner.
