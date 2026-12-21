package shell

import (
	"cmp"
	"errors"
	"image"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/state"
)

// twoLists is a state with two watchlists, the first the active one, and the chart on its first symbol.
const twoLists = `{"watchlists":{"Main":["BINANCE:BTCUSDT","BINANCE:ETHUSDT","US:AAPL"],"Swing":["BINANCE:DOGEUSDT","US:NVDA"]},"activeWatchlist":"Main"}`

// watchShell is a shell on stateJSON in a window of 1280 × 800 dp at scale, with its first chart on screen.
func watchShell(t *testing.T, stateJSON string, scale int) *testShell {
	t.Helper()
	ts := openTestShell(t, stateJSON, &memPrefs{}, image.Pt(1280, 800).Mul(scale), float32(scale))
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	return ts
}

// findIn is where the first text of the last frame that is exactly text and inside r is.
func findIn(w *kittest.Window, r image.Rectangle, text string) (image.Rectangle, bool) {
	for _, x := range w.Texts() {
		if x.Text == text && x.Bounds.In(r) {
			return x.Bounds, true
		}
	}
	return image.Rectangle{}, false
}

// findLast is where the last text of the last frame that is exactly text is: the one drawn over the others.
func findLast(w *kittest.Window, text string) (r image.Rectangle, ok bool) {
	for _, x := range w.Texts() {
		if x.Text == text {
			r, ok = x.Bounds, true
		}
	}
	return r, ok
}

// rowsRect is where the panel's rows are: under the head and the titles.
func (ts *testShell) rowsRect() image.Rectangle {
	r := ts.regions.side
	r.Min.Y += int(float32(wlHeadHeight+wlTitlesHeight) * ts.scale())
	if d := &ts.watchlist.details; !d.rect.Empty() { // the list ends over the details (details.go)
		r.Max.Y = d.rect.Min.Y - d.handle.Dy()
	}
	return r
}

// scale is the window's px per dp.
func (ts *testShell) scale() float32 { return float32(ts.regions.rail.Dx()) / railWidth }

// tickers is the symbols of the rows on screen, from the top: the texts that start where a row's symbol
// does.
func (ts *testShell) tickers() []string {
	rows := ts.rowsRect()
	x := rows.Min.X + int(wlSymbolLeft*ts.scale())
	var texts []kittest.Text
	for _, t := range ts.w.Texts() {
		if t.Bounds.In(rows) && t.Bounds.Min.X == x {
			texts = append(texts, t)
		}
	}
	slices.SortFunc(texts, func(a, b kittest.Text) int { return cmp.Compare(a.Bounds.Min.Y, b.Bounds.Min.Y) })
	out := make([]string, len(texts))
	for i, t := range texts {
		out[i] = t.Text
	}
	return out
}

// rowOf is the row whose symbol is ticker, which the test fails without.
func (ts *testShell) rowOf(t *testing.T, ticker string) image.Rectangle {
	t.Helper()
	rows := ts.rowsRect()
	r, ok := findIn(ts.w, rows, ticker)
	if !ok {
		t.Fatalf("the panel has no row %s: %q", ticker, ts.tickers())
	}
	// The row the text is in, as the table placed it: a section's heading over it isn't a row high.
	px := int(wlRowHeight * ts.scale())
	tab := &ts.watchlist.table
	flat, _ := tab.RowAt(r.Min.Y - rows.Min.Y + tab.Offset())
	top := rows.Min.Y + tab.RowTop(flat) - tab.Offset()
	return image.Rect(rows.Min.X, top, rows.Max.X, top+px)
}

// listNames is the state's lists in the file's order, and listOf the symbols of one; nil when the state
// has no such list.
func (ts *testShell) listNames() (names []string) {
	ts.store.View(func(st *state.State) { names = st.Watchlists.Keys() })
	return names
}

func (ts *testShell) listOf(name string) (syms []string) {
	ts.store.View(func(st *state.State) {
		if l, ok := st.Watchlists.Get(name); ok {
			syms = slices.Clone(l)
		}
	})
	return syms
}

// activeAndAll is the state's activeWatchlist and watchlistShowAll, "-" and -1 for none.
func (ts *testShell) activeAndAll() (active string, all int) {
	active, all = "-", -1
	ts.store.View(func(st *state.State) {
		if st.ActiveWatchlist != nil {
			active = *st.ActiveWatchlist
		}
		if st.WatchlistShowAll != nil {
			all = 0
			if *st.WatchlistShowAll {
				all = 1
			}
		}
	})
	return active, all
}

// menuLabels is the list menu's items, a line as "-".
func (ts *testShell) menuLabels() []string {
	var out []string
	for _, it := range ts.watchlist.menu.Items {
		switch {
		case it.Label == "":
			out = append(out, "-")
		case it.Picked:
			out = append(out, "["+it.Label+"]")
		default:
			out = append(out, it.Label)
		}
	}
	return out
}

// openListMenu clicks the head's button with the list's name.
func (ts *testShell) openListMenu(t *testing.T) {
	t.Helper()
	ts.w.Click(centre(button(t, ts.w, ts.watchlist.name.Label)))
	if !ts.watchlist.menu.IsOpen(&ts.host) {
		t.Fatal("the list menu didn't open")
	}
}

// pickList opens the list menu and clicks the item called label.
func (ts *testShell) pickList(t *testing.T, label string) {
	t.Helper()
	ts.openListMenu(t)
	r, ok := findIn(ts.w, ts.watchlist.menu.Rect(), label)
	if !ok {
		t.Fatalf("the list menu has no %q: %q", label, ts.menuLabels())
	}
	ts.w.Click(centre(r))
	ts.w.Frame()
}

// quote is a quote of price that is pct percent over the day's start.
func quote(price, pct float64) Quote { return Quote{Price: price, ChangePct: pct} }

// awaitResolve waits until the typed symbol's id has woken the window, and lays out the frame that takes it.
func (ts *testShell) awaitResolve(t *testing.T) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); ts.watchlist.resolves.pending() > 0; {
		select {
		case <-ts.data.woke:
		case <-time.After(time.Until(end)):
			t.Fatal("the symbol's id didn't wake the window")
		}
		ts.w.Frame()
	}
	ts.w.Frame()
}

func TestPanelShowsTheStatesLists(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "state", "testdata", "browser-full.json"))
	if err != nil {
		t.Fatal(err)
	}
	ts := watchShell(t, string(b), 1)
	// The file has All lists on and Crypto as the active list.
	ts.openListMenu(t)
	// In All lists the actions name the list they act on, the active one.
	want := []string{"Make a copy of Crypto…", "Rename Crypto", "Add section to Crypto…", "Clear Crypto", "Delete Crypto", "-", "Create new list…", "-", "Main", "Swing", "Crypto", "[All lists]"}
	if got := ts.menuLabels(); !slices.Equal(got, want) {
		t.Errorf("the menu has %q, want %q", got, want)
	}
	ts.w.Press(key.NameEscape, 0)
	if got, want := ts.tickers(), []string{"MAIN", "BTCUSDT", "ETHUSDT", "SOLUSDT", "AAPL", "NVDA", "SPY", "QQQ", "EURUSD", "SWING", "DOGEUSDT", "CRYPTO", "XRPUSDT"}; !slices.Equal(got, want) {
		t.Errorf("the rows are %q, want %q", got, want)
	}
	if _, ok := ts.w.FindButton(wlAllLists); !ok {
		t.Error("the head doesn't say All lists")
	}

	// One list: the rows of the active one, in the list's order.
	ts = watchShell(t, twoLists, 1)
	if got, want := ts.tickers(), []string{"BTCUSDT", "ETHUSDT", "AAPL"}; !slices.Equal(got, want) {
		t.Errorf("the rows are %q, want %q", got, want)
	}
	ts.openListMenu(t)
	want = []string{"Make a copy…", "Rename", "Add section…", "Clear list", "Delete list", "-", "Create new list…", "-", "[Main]", "Swing", wlAllLists}
	if got := ts.menuLabels(); !slices.Equal(got, want) {
		t.Errorf("the menu has %q, want %q", got, want)
	}
	// Without a quote a row has a dash in each column of numbers.
	if n := len(ts.textsIn(ts.rowOf(t, "AAPL"), wlNoQuote)); n != 3 {
		t.Errorf("a row without a quote has %d dashes, want 3", n)
	}
}

// textsIn is the texts of the last frame inside r that are exactly text.
func (ts *testShell) textsIn(r image.Rectangle, text string) (out []image.Rectangle) {
	for _, x := range ts.w.Texts() {
		if x.Text == text && x.Bounds.In(r) {
			out = append(out, x.Bounds)
		}
	}
	return out
}

func TestDefaultListIsShownButNotSaved(t *testing.T) {
	ts := watchShell(t, "", 1)
	want := []string{"BTCUSDT", "ETHUSDT", "SOLUSDT", "AAPL", "NVDA", "SPY", "QQQ", "EURUSD"}
	if got := ts.tickers(); !slices.Equal(got, want) {
		t.Errorf("the rows are %q, want the default list %q", got, want)
	}
	if _, ok := ts.w.FindButton("Main"); !ok {
		t.Error("the head doesn't name the default list")
	}
	// Opening a symbol, sorting and switching to All lists leave the lists out of the file.
	ts.w.Click(centre(ts.rowOf(t, "AAPL")))
	press(t, ts.w, "Last")
	ts.pickList(t, wlAllLists)
	if names := ts.listNames(); names != nil {
		t.Errorf("the state got watchlists %q without a change of a list", names)
	}
	if got := written(t, ts); got["watchlists"] != nil {
		t.Errorf("the file has watchlists: %v", got["watchlists"])
	}
	// The first change of a list writes the default with the change.
	ts.w.Move(centre(ts.rowOf(t, "SPY")))
	press(t, ts.w, "Remove SPY")
	ts.w.Frame()
	if got, want := ts.listOf("Main"), []string{"BINANCE:BTCUSDT", "BINANCE:ETHUSDT", "BINANCE:SOLUSDT", "US:AAPL", "US:NVDA", "US:QQQ", "FX:EURUSD"}; !slices.Equal(got, want) {
		t.Errorf("after removing one symbol the list is %q, want %q", got, want)
	}
}

func TestSwitchingLists(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	ts.pickList(t, "Swing")
	if active, all := ts.activeAndAll(); active != "Swing" || all != 0 {
		t.Errorf("after picking Swing the state has activeWatchlist %q and watchlistShowAll %d, want Swing and false", active, all)
	}
	if got, want := ts.tickers(), []string{"DOGEUSDT", "NVDA"}; !slices.Equal(got, want) {
		t.Errorf("the rows are %q, want %q", got, want)
	}
	if _, ok := ts.w.FindButton("Swing"); !ok {
		t.Error("the head doesn't name the list")
	}

	ts.pickList(t, wlAllLists)
	if active, all := ts.activeAndAll(); active != "Swing" || all != 1 {
		t.Errorf("after All lists the state has %q and %d, want Swing and true", active, all)
	}
	if got, want := ts.tickers(), []string{"MAIN", "BTCUSDT", "ETHUSDT", "AAPL", "SWING", "DOGEUSDT", "NVDA"}; !slices.Equal(got, want) {
		t.Errorf("the rows are %q, want both lists under their headings: %q", got, want)
	}
	// A heading has its list's count at the right, and a click on it makes its list the active one.
	rows := ts.rowsRect()
	head, _ := findIn(ts.w, rows, "MAIN")
	if n, ok := findIn(ts.w, rows, "3"); !ok || n.Max.X != rows.Max.X-wlCellPad || n.Min.Y != head.Min.Y {
		t.Errorf("Main's count is at %v (%v), want it to end 8 before the panel's right edge", n, ok)
	}
	ts.w.Click(centre(head))
	ts.w.Frame()
	if active, all := ts.activeAndAll(); active != "Main" || all != 1 {
		t.Errorf("after a click on Main's heading the state has %q and %d, want Main and true", active, all)
	}
	// All lists again shows the active list alone.
	ts.pickList(t, wlAllLists)
	if _, all := ts.activeAndAll(); all != 0 {
		t.Errorf("All lists picked again leaves watchlistShowAll at %d", all)
	}
	if got, want := ts.tickers(), []string{"BTCUSDT", "ETHUSDT", "AAPL"}; !slices.Equal(got, want) {
		t.Errorf("the rows are %q, want %q", got, want)
	}
	if got := ts.listNames(); !slices.Equal(got, []string{"Main", "Swing"}) {
		t.Errorf("the lists are %q", got)
	}
}

func TestAddASymbol(t *testing.T) {
	ts := searchShellOn(t, `{"watchlists":{"Main":["US:AAPL"]}}`, image.Pt(1280, 800), 1, map[string][]Symbol{"ETH": ethResults})
	add := button(t, ts.w, "Add symbol")
	ts.w.Click(centre(add))
	if !ts.searchOpen() {
		t.Fatal("+ didn't open symbol search")
	}
	ts.w.Type("eth")
	ts.awaitSearch(t)
	ts.w.Click(centre(ts.rowAt(0, 1)))
	ts.w.Frame()
	if got, want := ts.listOf("Main"), []string{"US:AAPL", "BINANCE:ETHUSDT"}; !slices.Equal(got, want) {
		t.Errorf("the list is %q, want %q", got, want)
	}
	if sym := ts.symbolOf(); sym != "" {
		t.Errorf("adding a symbol opened %q on the chart", sym)
	}
	// The dialog stays open for the next symbol, and the panel behind it has the new row.
	if !ts.searchOpen() {
		t.Fatal("the dialog closed after the pick")
	}
	if got, want := ts.tickers(), []string{"AAPL", "ETHUSDT"}; !slices.Equal(got, want) {
		t.Errorf("the rows are %q, want %q", got, want)
	}
	// Picking it again adds nothing.
	ts.w.Click(centre(ts.rowAt(0, 1)))
	ts.w.Frame()
	if got, want := ts.listOf("Main"), []string{"US:AAPL", "BINANCE:ETHUSDT"}; !slices.Equal(got, want) {
		t.Errorf("after picking it again the list is %q, want %q", got, want)
	}
	// The field has the keyboard again with its text selected: the next symbol is typed over it.
	ts.w.Frame()
	ts.w.Type("x")
	if got := ts.search.field.Text(); got != "X" {
		t.Errorf("after a pick, typing x left %q in the field, want X", got)
	}
	// The same after a pick with Enter, when the field never lost the keyboard: the text is selected, and
	// the next symbol replaces it instead of going after it.
	ts.w.Type("aa") // after the X
	ts.awaitSearch(t)
	ts.w.Press(key.NameReturn, 0)
	ts.awaitResolve(t)
	ts.w.Type("bbb")
	if got := ts.search.field.Text(); got != "BBB" {
		t.Errorf("after a pick with Enter, typing bbb left %q in the field, want BBB", got)
	}
	ts.awaitSearch(t)
	ts.w.Press(key.NameReturn, 0)
	ts.awaitResolve(t)
	if got, want := ts.listOf("Main"), []string{"US:AAPL", "BINANCE:ETHUSDT", "XAA", "BBB"}; !slices.Equal(got, want) {
		t.Errorf("after two symbols typed and entered the list is %q, want %q", got, want)
	}
	ts.w.Press(key.NameEscape, 0)
	if ts.searchOpen() {
		t.Error("Esc didn't close the dialog")
	}
	// The symbol button's search closes after a pick, as before.
	ts.openTyped(t, "eth")
	ts.w.Click(centre(ts.rowAt(1, 1)))
	if ts.searchOpen() || ts.symbolOf() != "COINBASE:ETHUSD" {
		t.Errorf("symbol search stayed open (%v) or opened %q", ts.searchOpen(), ts.symbolOf())
	}
}

func TestAddARawSymbol(t *testing.T) {
	ts := searchShellOn(t, `{"watchlists":{"Main":["US:AAPL"]}}`, image.Pt(1280, 800), 1, nil)
	ts.data.mu.Lock()
	ts.data.resolve = func(raw string) (string, error) { return "US:" + raw, nil }
	ts.data.mu.Unlock()
	ts.w.Click(centre(button(t, ts.w, "Add symbol")))
	ts.w.Type("zzz")
	ts.awaitSearch(t)
	ts.w.Press(key.NameReturn, 0)
	ts.awaitResolve(t)
	ts.data.mu.Lock()
	resolved := slices.Clone(ts.data.resolved)
	ts.data.mu.Unlock()
	if !slices.Equal(resolved, []string{"ZZZ"}) {
		t.Errorf("Resolve was asked for %q, want ZZZ", resolved)
	}
	if got, want := ts.listOf("Main"), []string{"US:AAPL", "US:ZZZ"}; !slices.Equal(got, want) {
		t.Errorf("the list is %q, want %q", got, want)
	}
}

func TestAddFails(t *testing.T) {
	ts := searchShellOn(t, "", image.Pt(1280, 800), 1, nil)
	ts.data.mu.Lock()
	ts.data.resolve = func(string) (string, error) { return "", errors.New("no data source knows ZZZ") }
	ts.data.mu.Unlock()
	ts.w.Click(centre(button(t, ts.w, "Add symbol")))
	ts.w.Type("zzz")
	ts.awaitSearch(t)
	ts.w.Press(key.NameReturn, 0)
	ts.awaitResolve(t)
	ts.w.Frame()
	if _, ok := ts.w.Find("no data source knows ZZZ"); !ok {
		t.Error("the failure isn't in a toast")
	}
	if names := ts.listNames(); names != nil {
		t.Errorf("a failed add wrote the lists %q", names)
	}
}

func TestOpenASymbol(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	before := len(ts.data.calls())
	ts.w.Click(centre(ts.rowOf(t, "AAPL")))
	if sym := ts.symbolOf(); sym != "US:AAPL" {
		t.Errorf("after a click on AAPL's row the state's symbol is %q", sym)
	}
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	calls := ts.data.calls()
	if len(calls) != before+1 || calls[len(calls)-1].Symbol != "US:AAPL" {
		t.Errorf("the loads are %v, want one more, of US:AAPL", calls[before:])
	}
	if got := ts.listOf("Main"); len(got) != 3 {
		t.Errorf("opening a symbol changed the list: %q", got)
	}
}

func TestRemoveASymbol(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	if _, ok := ts.w.FindButton("Remove ETHUSDT"); ok {
		t.Fatal("a row has its remove button without the pointer")
	}
	row := ts.rowOf(t, "ETHUSDT")
	ts.w.Move(centre(row))
	b := button(t, ts.w, "Remove ETHUSDT")
	if want := image.Rect(row.Max.X-wlRemoveRight-wlRemove, row.Min.Y+4, row.Max.X-wlRemoveRight, row.Min.Y+4+wlRemove); b != want {
		t.Errorf("the remove button is at %v, want %v", b, want)
	}
	ts.w.Click(centre(b))
	ts.w.Frame()
	if got, want := ts.listOf("Main"), []string{"BINANCE:BTCUSDT", "US:AAPL"}; !slices.Equal(got, want) {
		t.Errorf("the list is %q, want %q", got, want)
	}
	if got, want := ts.tickers(), []string{"BTCUSDT", "AAPL"}; !slices.Equal(got, want) {
		t.Errorf("the rows are %q, want %q", got, want)
	}
	if sym := ts.symbolOf(); sym != "" {
		t.Errorf("the click on the remove button opened %q", sym)
	}
	// In All lists the symbol goes from the row's list only.
	ts = watchShell(t, `{"watchlists":{"A":["US:AAPL","US:SPY"],"B":["US:SPY"]},"watchlistShowAll":true}`, 1)
	rows := ts.textsIn(ts.rowsRect(), "SPY")
	if len(rows) != 2 {
		t.Fatalf("SPY has %d rows, want one in each list", len(rows))
	}
	ts.w.Move(centre(rows[1]))
	press(t, ts.w, "Remove SPY")
	ts.w.Frame()
	if a, b := ts.listOf("A"), ts.listOf("B"); !slices.Equal(a, []string{"US:AAPL", "US:SPY"}) || len(b) != 0 || b == nil {
		t.Errorf("the lists are %q and %q, want SPY gone from B only", a, b)
	}
	if _, ok := findIn(ts.w, ts.rowsRect(), wlEmptySection); !ok {
		t.Errorf("the empty list doesn't say so: %q", ts.tickers())
	}
}

func TestCurrentRowIsMarked(t *testing.T) {
	ts := watchShell(t, `{"panes":[{"symbol":"US:SPY"}],"watchlists":{"A":["US:AAPL","US:SPY"],"B":["US:SPY","US:QQQ"]},"watchlistShowAll":true}`, 1)
	// Counted with the headings: A, AAPL, SPY, B, SPY, QQQ.
	var marked []int
	for flat := range 7 {
		if ts.watchlist.table.Marked(flat) {
			marked = append(marked, flat)
		}
	}
	if !slices.Equal(marked, []int{2, 4}) {
		t.Errorf("the marked rows are %v, want the chart's symbol in both lists: 2 and 4", marked)
	}
	if ts.watchlist.table.MarkColour != watchColoursOf(ts.th).mark {
		t.Errorf("the mark's colour is %v", ts.watchlist.table.MarkColour)
	}
	// It follows the chart.
	ts.w.Click(centre(ts.rowOf(t, "QQQ")))
	ts.w.Frame()
	marked = marked[:0]
	for flat := range 7 {
		if ts.watchlist.table.Marked(flat) {
			marked = append(marked, flat)
		}
	}
	if !slices.Equal(marked, []int{5}) {
		t.Errorf("after opening QQQ the marked rows are %v, want 5", marked)
	}
}

// The chart's symbol is in view when the panel first shows it, in a list longer than the panel.
func TestTheChartsSymbolIsScrolledIntoView(t *testing.T) {
	syms := make([]string, 100)
	for i := range syms {
		syms[i] = `"US:S` + strings.Repeat("X", i%3) + string(rune('A'+i%26)) + string(rune('A'+i/26)) + `"`
	}
	ts := watchShell(t, `{"panes":[{"symbol":`+syms[80]+`}],"watchlists":{"Main":[`+strings.Join(syms, ",")+`]}}`, 1)
	want := strings.Trim(strings.TrimPrefix(syms[80], `"US:`), `"`)
	if !slices.Contains(ts.tickers(), want) {
		t.Errorf("the chart's symbol %s isn't in view: %q", want, ts.tickers())
	}
}

func TestNewListDialog(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	d := &ts.watchlist.named
	ts.pickList(t, "Create new list…")
	if !d.dialog.IsOpen(&ts.host) {
		t.Fatal("the dialog didn't open")
	}
	ts.w.Frame()
	if _, ok := ts.w.Find("Create new list"); !ok {
		t.Error("the dialog isn't titled Create new list")
	}
	button(t, ts.w, "Cancel")
	button(t, ts.w, "Create")
	if !d.ok.Disabled {
		t.Error("Create is on with an empty name")
	}
	ts.w.Type("Main")
	if !d.ok.Disabled {
		t.Error("Create is on with the name of a list there is")
	}
	ts.w.Press(key.NameReturn, 0) // does nothing
	if !d.dialog.IsOpen(&ts.host) || len(ts.listNames()) != 2 {
		t.Fatal("Enter created a list with a taken name")
	}
	ts.w.Type(" 2")
	if d.ok.Disabled {
		t.Fatal("Create is off with a new name")
	}
	press(t, ts.w, "Create")
	ts.w.Frame()
	if d.dialog.IsOpen(&ts.host) {
		t.Error("the dialog stayed open")
	}
	if got := ts.listNames(); !slices.Equal(got, []string{"Main", "Swing", "Main 2"}) {
		t.Errorf("the lists are %q", got)
	}
	if got := ts.listOf("Main 2"); got == nil || len(got) != 0 {
		t.Errorf("the new list is %q, want an empty one", got)
	}
	if active, all := ts.activeAndAll(); active != "Main 2" || all != -1 {
		t.Errorf("the state has activeWatchlist %q and watchlistShowAll %d, want the new list and none", active, all)
	}
	if _, ok := findIn(ts.w, ts.rowsRect(), wlEmptyList); !ok {
		t.Errorf("the new list doesn't say it is empty: %q", ts.tickers())
	}

	// Enter in the field creates too, and Cancel and Esc don't.
	ts.pickList(t, "Create new list…")
	ts.w.Frame()
	ts.w.Type("Third")
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if got := ts.listNames(); !slices.Equal(got, []string{"Main", "Swing", "Main 2", "Third"}) {
		t.Errorf("after Enter the lists are %q", got)
	}
	for _, leave := range []func(){func() { press(t, ts.w, "Cancel") }, func() { ts.w.Press(key.NameEscape, 0) }} {
		ts.pickList(t, "Create new list…")
		ts.w.Frame()
		ts.w.Type("Never")
		leave()
		ts.w.Frame()
		if d.dialog.IsOpen(&ts.host) || len(ts.listNames()) != 4 {
			t.Errorf("leaving the dialog left it open (%v) or made a list: %q", d.dialog.IsOpen(&ts.host), ts.listNames())
		}
	}
}

func TestRenameListDialog(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	d := &ts.watchlist.named
	ts.pickList(t, "Rename")
	ts.w.Frame()
	if _, ok := ts.w.Find("Rename list"); !ok {
		t.Error("the dialog isn't titled Rename list")
	}
	if got := d.field.Text(); got != "Main" {
		t.Errorf("the field has %q, want the list's name", got)
	}
	if !d.ok.Disabled {
		t.Error("Rename is on with the name the list has")
	}
	// The name is selected: typing replaces it.
	ts.w.Type("Core")
	if got := d.field.Text(); got != "Core" {
		t.Fatalf("typing over the selected name left %q", got)
	}
	press(t, ts.w, "Rename")
	ts.w.Frame()
	if got := ts.listNames(); !slices.Equal(got, []string{"Core", "Swing"}) {
		t.Errorf("the lists are %q, want Core in Main's place", got)
	}
	if got := ts.listOf("Core"); len(got) != 3 {
		t.Errorf("the renamed list has %q", got)
	}
	if active, _ := ts.activeAndAll(); active != "Core" {
		t.Errorf("activeWatchlist is %q, want it to follow the name", active)
	}
	if _, ok := ts.w.FindButton("Core"); !ok {
		t.Error("the head doesn't have the new name")
	}
}

func TestDeleteListDialog(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	d := &ts.watchlist.confirm
	ts.pickList(t, "Delete list")
	ts.w.Frame()
	if _, ok := ts.w.Find(`Delete the list "Main"?`); !ok {
		t.Error("the dialog doesn't ask about the list by its name")
	}
	press(t, ts.w, "Cancel")
	ts.w.Frame()
	if d.dialog.IsOpen(&ts.host) || len(ts.listNames()) != 2 {
		t.Fatalf("Cancel left the dialog open or deleted: %q", ts.listNames())
	}
	ts.pickList(t, "Delete list")
	ts.w.Frame()
	press(t, ts.w, "Delete")
	ts.w.Frame()
	if got := ts.listNames(); !slices.Equal(got, []string{"Swing"}) {
		t.Errorf("the lists are %q, want Swing alone", got)
	}
	if active, _ := ts.activeAndAll(); active != "Swing" {
		t.Errorf("activeWatchlist is %q, want the first list left", active)
	}
	if got, want := ts.tickers(), []string{"DOGEUSDT", "NVDA"}; !slices.Equal(got, want) {
		t.Errorf("the rows are %q, want %q", got, want)
	}

	// The last list stays: a toast, and no dialog.
	ts.pickList(t, "Delete list")
	ts.w.Frame()
	if d.dialog.IsOpen(&ts.host) {
		t.Error("the dialog opened for the last list")
	}
	if _, ok := ts.w.Find(wlKeepOne); !ok {
		t.Error("there is no toast about the last list")
	}
	if got := ts.listNames(); !slices.Equal(got, []string{"Swing"}) {
		t.Errorf("the lists are %q", got)
	}
}

func TestCopyAndClearAList(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	ts.pickList(t, "Make a copy…")
	ts.w.Frame()
	if got := ts.watchlist.named.field.Text(); got != "Main copy" {
		t.Errorf("the field has %q", got)
	}
	press(t, ts.w, "Create")
	ts.w.Frame()
	if got := ts.listNames(); !slices.Equal(got, []string{"Main", "Swing", "Main copy"}) {
		t.Errorf("the lists are %q", got)
	}
	if got := ts.listOf("Main copy"); !slices.Equal(got, ts.listOf("Main")) || len(got) != 3 {
		t.Errorf("the copy has %q", got)
	}
	if active, _ := ts.activeAndAll(); active != "Main copy" {
		t.Errorf("activeWatchlist is %q", active)
	}

	ts.pickList(t, "Clear list")
	ts.w.Frame()
	if _, ok := ts.w.Find(`Clear the list "Main copy"?`); !ok {
		t.Error("the dialog doesn't ask about the list by its name")
	}
	press(t, ts.w, "Clear")
	ts.w.Frame()
	if got := ts.listOf("Main copy"); got == nil || len(got) != 0 {
		t.Errorf("the cleared list is %q", got)
	}
	if got := ts.listOf("Main"); len(got) != 3 {
		t.Errorf("clearing the copy changed Main: %q", got)
	}
}

// sortQuotes are quotes for twoLists' Main: BTCUSDT is the dearest and fell, AAPL rose the most.
var sortQuotes = map[string]Quote{
	"BINANCE:BTCUSDT": quote(47000, -2), "BINANCE:ETHUSDT": quote(1500, 1), "US:AAPL": quote(350, 5),
}

func TestSortByAColumn(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	ts.setQuotes(sortQuotes)
	ts.w.Frame()
	own := []string{"BTCUSDT", "ETHUSDT", "AAPL"}
	check := func(when string, want ...string) {
		t.Helper()
		ts.w.Frame()
		if got := ts.tickers(); !slices.Equal(got, want) {
			t.Errorf("%s: the rows are %q, want %q", when, got, want)
		}
	}
	check("unsorted", own...)
	if _, ok := ts.w.FindButton(ts.watchlist.reset.Tip.Name); ok {
		t.Error("the button that undoes the sorting is there without one")
	}
	// As on tradingview.com: the first click sorts with the smallest first, the next one turns it round,
	// and the one after that turns it back. The list's own order comes back with the button at the right.
	press(t, ts.w, "Last")
	check("Last", "AAPL", "ETHUSDT", "BTCUSDT")
	press(t, ts.w, "Last")
	check("Last twice", "BTCUSDT", "ETHUSDT", "AAPL")
	press(t, ts.w, "Last")
	check("Last three times", "AAPL", "ETHUSDT", "BTCUSDT")
	press(t, ts.w, "Chg%")
	check("Chg%", "BTCUSDT", "ETHUSDT", "AAPL")
	press(t, ts.w, "Chg%")
	check("Chg% twice", "AAPL", "ETHUSDT", "BTCUSDT")
	press(t, ts.w, "Chg")
	check("Chg", "BTCUSDT", "ETHUSDT", "AAPL") // −959.18, 14.85, 16.67
	press(t, ts.w, "Symbol")
	check("Symbol", "AAPL", "BTCUSDT", "ETHUSDT")
	press(t, ts.w, "Symbol")
	check("Symbol twice", "ETHUSDT", "BTCUSDT", "AAPL")

	// The state's list keeps its order, and the sorting isn't in the file.
	if got, want := ts.listOf("Main"), []string{"BINANCE:BTCUSDT", "BINANCE:ETHUSDT", "US:AAPL"}; !slices.Equal(got, want) {
		t.Errorf("the state's list is %q, want its own order %q", got, want)
	}
	// A symbol without a quote is last either way.
	ts.setQuotes(map[string]Quote{"BINANCE:BTCUSDT": quote(47000, -2), "US:AAPL": quote(350, 5)})
	press(t, ts.w, "Last")
	check("Last, one without a quote", "AAPL", "BTCUSDT", "ETHUSDT")
	press(t, ts.w, "Last")
	check("Last twice, one without a quote", "BTCUSDT", "AAPL", "ETHUSDT")

	// So is one whose change isn't known (a Binance pair whose daily bars failed), by Chg% and by Chg.
	ts.setQuotes(map[string]Quote{"BINANCE:BTCUSDT": quote(47000, math.NaN()), "BINANCE:ETHUSDT": quote(1500, 1), "US:AAPL": quote(350, 5)})
	press(t, ts.w, "Chg%")
	check("Chg%, one without a change", "ETHUSDT", "AAPL", "BTCUSDT")
	press(t, ts.w, "Chg%")
	check("Chg% twice, one without a change", "AAPL", "ETHUSDT", "BTCUSDT")
	press(t, ts.w, "Chg")
	check("Chg, one without a change", "ETHUSDT", "AAPL", "BTCUSDT")
	press(t, ts.w, "Last") // back to Last, largest first, as before
	press(t, ts.w, "Last")

	reset := button(t, ts.w, ts.watchlist.reset.Tip.Name)
	ts.w.Click(centre(reset))
	check("after the button", own...)
	if _, ok := ts.w.FindButton(ts.watchlist.reset.Tip.Name); ok {
		t.Error("the button stays after it was used")
	}

	// In All lists each list is sorted by itself.
	ts.pickList(t, wlAllLists)
	ts.setQuotes(map[string]Quote{
		"BINANCE:BTCUSDT": quote(47000, -2), "BINANCE:ETHUSDT": quote(1500, 1), "US:AAPL": quote(350, 5),
		"BINANCE:DOGEUSDT": quote(0.1, 3), "US:NVDA": quote(900, -1),
	})
	ts.w.Frame() // the titles where these quotes put them
	press(t, ts.w, "Last")
	check("All lists by Last", "MAIN", "AAPL", "ETHUSDT", "BTCUSDT", "SWING", "DOGEUSDT", "NVDA")
}

// edges is where the three columns of numbers start and end, from what a frame drew: the left edge of the
// widest text of each and the right edge they share.
func (ts *testShell) numberEdges() [3][2]int {
	e := ts.watchlist.table.Edges()
	return [3][2]int{{e[1], e[2]}, {e[2], e[3]}, {e[3], e[4]}}
}

func TestPriceColumnsKeepTheirWidth(t *testing.T) {
	for _, scale := range []int{1, 2} {
		ts := watchShell(t, twoLists, scale)
		quotes := map[string]Quote{"BINANCE:BTCUSDT": quote(99999, 0), "BINANCE:ETHUSDT": quote(9.99, 0), "US:AAPL": quote(250, 0)}
		show := func() ([3][2]int, map[string]int) {
			ts.setQuotes(quotes)
			ts.w.Frame()
			rights := map[string]int{}
			for _, x := range ts.w.Texts() {
				if x.Bounds.In(ts.regions.side) {
					rights[x.Text] = x.Bounds.Max.X - ts.regions.side.Min.X
				}
			}
			return ts.numberEdges(), rights
		}
		before, at := show()
		width := ts.regions.side.Dx()
		pad := wlCellPad * scale
		// The numbers end 8 dp before their columns' right edges, and the last column ends at the panel's.
		if before[2][1] != width || at["0.00%"] != width-pad || at["99,999.00"] != before[0][1]-pad || at["9.99"] != before[0][1]-pad {
			t.Fatalf("%d×: the columns are %v in a panel of %d, the numbers end at %v", scale, before, width, at)
		}
		// Each column is as wide as its widest number and the 8.
		gtx := layout.Context{Metric: unit.Metric{PxPerDp: float32(scale), PxPerSp: float32(scale)}}
		if w, want := before[0][1]-before[0][0], ts.th.MeasureFigures(gtx, "99,999.00", kit.Quote)+pad; w != want {
			t.Errorf("%d×: the Last column is %d wide, want its widest number and the padding: %d", scale, w, want)
		}

		// A price that gets a digit longer, in a row that isn't the widest: nothing moves.
		quotes["BINANCE:ETHUSDT"] = quote(10.00, 0)
		after, at2 := show()
		if after != before {
			t.Errorf("%d×: 9.99 to 10.00 moved the columns from %v to %v", scale, before, after)
		}
		if at2["10.00"] != at["9.99"] || at2["250.00"] != at["250.00"] || at2["Last"] != at["Last"] {
			t.Errorf("%d×: 9.99 to 10.00 moved a number or a title: %v, before %v", scale, at2, at)
		}

		// The widest price gets a digit longer. As on tradingview.com, whose columns are as wide as their
		// widest number, its column takes the room from the symbols: every number and title still ends
		// where it did, and the other two columns are where they were.
		quotes["BINANCE:BTCUSDT"] = quote(100000, 0)
		wider, at3 := show()
		// A digit's box is 0.6 em, a fraction of a px: the column grows by what the longer text measures more.
		digit := ts.th.MeasureFigures(gtx, "100,000.00", kit.Quote) - ts.th.MeasureFigures(gtx, "99,999.00", kit.Quote)
		if wider[1] != before[1] || wider[2] != before[2] || wider[0][1] != before[0][1] {
			t.Errorf("%d×: 99,999.00 to 100,000.00 moved a column's right edge or another column: %v, before %v", scale, wider, before)
		}
		if grew := before[0][0] - wider[0][0]; grew != digit {
			t.Errorf("%d×: the Last column grew by %d, want one digit's box of %d", scale, grew, digit)
		}
		if at3["100,000.00"] != at["99,999.00"] || at3["10.00"] != at["9.99"] || at3["Last"] != at["Last"] || at3["Chg"] != at["Chg"] || at3["0.00%"] != at["0.00%"] {
			t.Errorf("%d×: 99,999.00 to 100,000.00 moved where a number or a title ends: %v, before %v", scale, at3, at)
		}
		// Numbers with as many digits are as wide as each other, whatever the digits.
		quotes["BINANCE:BTCUSDT"] = quote(111111, 0)
		same, _ := show()
		if same != wider {
			t.Errorf("%d×: 100,000.00 to 111,111.00 moved the columns from %v to %v", scale, wider, same)
		}
	}
}

func TestABrowserChangeShowsUp(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	drainWakes(ts)
	patch(t, ts, "watchlists", `{"Main":["BINANCE:BTCUSDT","BINANCE:ETHUSDT","US:AAPL","US:TSLA"],"Swing":["BINANCE:DOGEUSDT","US:NVDA"]}`)
	if len(ts.data.woke) == 0 {
		t.Fatal("a change of the lists from the browser didn't wake the window")
	}
	ts.w.Frame()
	if got, want := ts.tickers(), []string{"BTCUSDT", "ETHUSDT", "AAPL", "TSLA"}; !slices.Equal(got, want) {
		t.Errorf("in the next frame the rows are %q, want %q", got, want)
	}
	// The same for the active list and All lists.
	patch(t, ts, "activeWatchlist", `"Swing"`)
	ts.w.Frame()
	if got, want := ts.tickers(), []string{"DOGEUSDT", "NVDA"}; !slices.Equal(got, want) {
		t.Errorf("after the browser picked Swing the rows are %q, want %q", got, want)
	}
	patch(t, ts, "watchlistShowAll", `true`)
	ts.w.Frame()
	if got := ts.tickers(); len(got) != 8 || got[0] != "MAIN" {
		t.Errorf("after the browser picked All lists the rows are %q", got)
	}
}

// A change reads the lists inside its own update: what the browser changed since the last frame stays.
func TestAChangeKeepsWhatTheBrowserJustChanged(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	row := ts.rowOf(t, "AAPL")
	ts.w.Move(centre(row))
	b := button(t, ts.w, "Remove AAPL")
	// The browser adds TSLA, and no frame is drawn before the click.
	patch(t, ts, "watchlists", `{"Main":["BINANCE:BTCUSDT","BINANCE:ETHUSDT","US:AAPL","US:TSLA"],"Swing":["BINANCE:DOGEUSDT","US:NVDA"]}`)
	ts.w.Click(centre(b))
	ts.w.Frame()
	if got, want := ts.listOf("Main"), []string{"BINANCE:BTCUSDT", "BINANCE:ETHUSDT", "US:TSLA"}; !slices.Equal(got, want) {
		t.Errorf("the list is %q, want the browser's TSLA kept and AAPL gone: %q", got, want)
	}
}

func TestKeysDontLeakFromTheDialogs(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	ts.pickList(t, "Create new list…")
	ts.w.Frame()
	ts.w.Type("e4")
	if ts.searchOpen() || ts.boxOpen() {
		t.Error("a key typed in the new-list field opened symbol search or the change-interval box")
	}
	if got := ts.watchlist.named.field.Text(); got != "e4" {
		t.Errorf("the field has %q, want e4", got)
	}
	// Nor under the dialog that asks before a delete, which has no field.
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	ts.pickList(t, "Delete list")
	ts.w.Frame()
	ts.w.Type("e")
	if ts.searchOpen() {
		t.Error("a letter typed under the delete dialog opened symbol search")
	}
}

// Lists whose names are whole numbers are where today's browser version shows them: first, the smallest
// first. The file keeps its order.
func TestListsAreInTheBrowsersOrder(t *testing.T) {
	ts := watchShell(t, `{"watchlists":{"Main":["US:AAPL"],"2024":["US:SPY"],"7":["US:QQQ"],"007":["US:NVDA"]},"watchlistShowAll":true}`, 1)
	if got, want := ts.tickers(), []string{"7", "QQQ", "2024", "SPY", "MAIN", "AAPL", "007", "NVDA"}; !slices.Equal(got, want) {
		t.Errorf("the lists are shown as %q, want %q", got, want)
	}
	if got := ts.listNames(); !slices.Equal(got, []string{"Main", "2024", "7", "007"}) {
		t.Errorf("the file's order is %q", got)
	}
	// With no activeWatchlist the active list is the browser's first.
	if ts.shown.ActiveList != "7" {
		t.Errorf("the active list is %q, want 7", ts.shown.ActiveList)
	}
	// After a delete of the active list the next one is the browser's first too. (All lists is on: the
	// entry names the list.)
	ts.pickList(t, "Delete 7")
	ts.w.Frame()
	press(t, ts.w, "Delete")
	ts.w.Frame()
	if active, _ := ts.activeAndAll(); active != "2024" {
		t.Errorf("after deleting 7 the active list is %q, want 2024", active)
	}
}

// A member of "watchlists" that isn't a list has its name taken: a new list of that name would replace it.
func TestTheNameOfAnOddMemberIsTaken(t *testing.T) {
	ts := watchShell(t, `{"watchlists":{"Main":["US:AAPL"],"Odd":{"x":1}}}`, 1)
	d := &ts.watchlist.named
	ts.pickList(t, "Create new list…")
	ts.w.Frame()
	ts.w.Type("Odd")
	if !d.ok.Disabled {
		t.Error("Create is on with the name of a member that isn't a list")
	}
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if got := written(t, ts); !isJSON(t, got["watchlists"], `{"Main":["US:AAPL"],"Odd":{"x":1}}`) {
		t.Errorf("the file's watchlists are %v", got["watchlists"])
	}
	ts.w.Type("er")
	if d.ok.Disabled {
		t.Error("Create is off with a free name")
	}
}

// A state with a "watchlists" that has no list says so, and the first symbol makes the list.
func TestAStateWithoutALists(t *testing.T) {
	ts := searchShellOn(t, `{"watchlists":{}}`, image.Pt(1280, 800), 1, map[string][]Symbol{"ETH": ethResults})
	if _, ok := findIn(ts.w, ts.rowsRect(), wlEmptyList); !ok {
		t.Errorf("the panel doesn't say the list is empty: %q", ts.tickers())
	}
	ts.w.Click(centre(button(t, ts.w, "Add symbol")))
	ts.w.Type("eth")
	ts.awaitSearch(t)
	ts.w.Click(centre(ts.rowAt(0, 1)))
	ts.w.Frame()
	if got := ts.listOf("Main"); !slices.Equal(got, []string{"BINANCE:ETHUSDT"}) {
		t.Errorf("the first symbol made the list %q", got)
	}
}

// The numbers' texts are tradingview.com's: no plus sign, a minus sign for a fall, and the change in the
// price's unit worked out from the percent.
func TestQuoteTexts(t *testing.T) {
	for _, tc := range []struct {
		sym                 string
		q                   Quote
		last, chg, pct, dir string
	}{
		{"INDEX:SPX", quote(7222.54, -1.02), "7,222.54", "−74.43", "−1.02%", "down"},
		{"US:VIX", quote(23.26, 7.34), "23.26", "1.59", "7.34%", "up"},
		{"BINANCE:SOLUSDT", quote(100, 0), "100.00", "0.00", "0.00%", "flat"},
		{"US:KO", quote(97.0501, 1), "97.05", "0.96", "1.00%", "up"},
		{"FX:EURUSD", quote(1.08695650100708, -0.0174), "1.08696", "−0.00019", "−0.02%", "down"},
		{"FX:USDJPY", quote(160.886, 0.1), "160.886", "0.161", "0.10%", "up"},
	} {
		w := newWlQuote(tc.sym, tc.q, nil)
		dir := map[int]string{1: "up", -1: "down", 0: "flat"}[w.dir]
		if w.text[wlLast] != tc.last || w.text[wlChg] != tc.chg || w.text[wlPct] != tc.pct || dir != tc.dir {
			t.Errorf("%+v is shown as %q %q %q %s, want %q %q %q %s", tc.q, w.text[wlLast], w.text[wlChg], w.text[wlPct], dir, tc.last, tc.chg, tc.pct, tc.dir)
		}
	}
	// In the panel a rise is in the up colour's column and a symbol whose quote failed has dashes.
	ts := watchShell(t, twoLists, 1)
	ts.setQuotes(map[string]Quote{"BINANCE:BTCUSDT": quote(7222.54, -1.02), "US:AAPL": {Err: "no data"}})
	ts.w.Frame()
	if _, ok := findIn(ts.w, ts.rowOf(t, "BTCUSDT"), "−1.02%"); !ok {
		t.Error("the row doesn't show the change")
	}
	if n := len(ts.textsIn(ts.rowOf(t, "AAPL"), wlNoQuote)); n != 3 {
		t.Errorf("a row whose quote failed has %d dashes, want 3", n)
	}
	// A quote that goes away leaves dashes again.
	ts.setQuotes(nil)
	ts.w.Frame()
	if n := len(ts.textsIn(ts.rowOf(t, "BTCUSDT"), wlNoQuote)); n != 3 {
		t.Errorf("a row whose quote is gone has %d dashes, want 3", n)
	}
}

// A frame costs what the rows in view cost: a list of 500 symbols allocates no more than one of 30.
func TestRowsOutOfViewCostNothing(t *testing.T) {
	allocs := func(n int) float64 {
		syms := make([]string, n)
		quotes := map[string]Quote{}
		for i := range syms {
			id := "US:S" + string(rune('A'+i%26)) + string(rune('A'+i/26%26)) + string(rune('A'+i/676))
			syms[i] = `"` + id + `"`
			quotes[id] = quote(100+float64(i), float64(i%7)-3)
		}
		ts, ft := quoteShell(t, `{"watchlists":{"Main":[`+strings.Join(syms, ",")+`]}}`, fixedQuotes(nil))
		ts.setQuotes(quotes)
		for range 3 {
			ts.w.Frame()
		}
		// The quotes' goroutine is idle, waiting for a tick: what it allocates isn't counted with the frame.
		ts.asked(t)
		ft.tick(5 * time.Second)
		ts.asked(t)
		ft.tick(5 * time.Second)
		if got := len(ts.tickers()); got < 20 || got > 30 {
			t.Fatalf("%d rows are drawn of %d, want those in view", got, n)
		}
		// The least of three counts: a garbage collection in the middle of one empties the pools, and the
		// frames after it allocate to fill them again, which is no cost of the rows.
		least := testing.AllocsPerRun(20, ts.w.Frame)
		for range 2 {
			least = min(least, testing.AllocsPerRun(20, ts.w.Frame))
		}
		return least
	}
	few, many := allocs(30), allocs(500)
	if many > few {
		t.Errorf("a frame with 500 symbols allocates %v times, one with 30 %v", many, few)
	}
}

// A frame right after a garbage collection costs what any other frame costs. A collection empties every
// sync.Pool, and the first use of one after it allocates twice to set the pool up again: a frame that
// parses the chart's interval with series.ParseTf's regular expression, as each one did to look for live
// bars that hadn't come, cost two allocations more after each collection. Under the race detector, which
// collects more often, that made TestRowsOutOfViewCostNothing's mean of twenty frames come out one higher
// by chance.
func TestAFrameAfterACollectionCostsTheSame(t *testing.T) {
	ts, ft := quoteShell(t, `{"watchlists":{"Main":["US:AAPL","US:MSFT"]}}`, fixedQuotes(nil))
	ts.setQuotes(map[string]Quote{"US:AAPL": quote(100, 1), "US:MSFT": quote(200, -1)})
	for range 3 {
		ts.w.Frame()
	}
	ts.asked(t)
	ft.tick(5 * time.Second)
	ts.asked(t)
	ft.tick(5 * time.Second)
	// One frame's allocations, counted by hand: testing.AllocsPerRun runs a frame before it counts, which
	// would be the one after the collection.
	frame := func() uint64 {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		ts.w.Frame()
		runtime.ReadMemStats(&after)
		return after.Mallocs - before.Mallocs
	}
	// The count is the whole program's (runtime.MemStats), so now and then it has an allocation or a few
	// of another goroutine or of the runtime in it: about one frame in some thousands, after a collection
	// or not. What a frame costs is therefore the least of ten, which such a stray can't lower. A cost
	// that every frame after a collection has, as the two allocations of a sync.Pool set up again, is in
	// all ten and so in their least.
	least := func(before func()) uint64 {
		n := ^uint64(0)
		for range 10 {
			before()
			n = min(n, frame())
		}
		return n
	}
	frame() // the counter's own first use
	usual := least(func() {})
	if after := least(runtime.GC); after != usual {
		t.Fatalf("the frame after a collection allocates %d times, any other %d", after, usual)
	}
}

func TestWatchlistSizes(t *testing.T) {
	for _, scale := range []int{1, 2} {
		ts := watchShell(t, twoLists, scale)
		ts.setQuotes(sortQuotes)
		ts.w.Frame()
		px := func(dp int) int { return dp * scale }
		side := ts.regions.side
		gtx := layout.Context{Metric: unit.Metric{PxPerDp: float32(scale), PxPerSp: float32(scale)}}
		at := func(r image.Rectangle) image.Rectangle { return r.Sub(side.Min) } // from the panel's corner
		want := func(what string, got, want image.Rectangle) {
			t.Helper()
			if got != want {
				t.Errorf("%d×: %s is at %v, want %v", scale, what, got, want)
			}
		}

		// The head: the name's button 8 from the left and 7 from the top, 34 high, as wide as 8, the name,
		// the chevron's 24 and 1; + in the kit's 34 of TradingView's 38, 10 from the right.
		name := ts.th.Measure(gtx, "Main", kit.Heavy)
		want("the name's button", at(button(t, ts.w, "Main")), image.Rect(px(8), px(7), px(8+8+24+1)+name.X, px(7+34)))
		label, _ := findIn(ts.w, side, "Main")
		want("the name", at(label), image.Rectangle{Min: image.Pt(px(16), px(7)+(px(34)-name.Y)/2), Max: image.Pt(px(16)+name.X, px(7)+(px(34)-name.Y)/2+name.Y)})
		want("+", at(button(t, ts.w, "Add symbol")), image.Rect(side.Dx()-px(10+34), px(7), side.Dx()-px(10), px(7+34)))

		// The titles: a row of 28 under the head's 48; Symbol 16 from the left, each number's title ending
		// 8 left of its numbers, which end 8 before their column's right edge.
		line := ts.th.Measure(gtx, "", kit.Roomy).Y
		titleY := px(48) + (px(28)-px(1)-line)/2
		e := ts.watchlist.table.Edges()
		for c, title := range wlTitles {
			r, ok := findIn(ts.w, side, title)
			if !ok {
				t.Fatalf("%d×: there is no title %s", scale, title)
			}
			r = at(r)
			if r.Min.Y != titleY || r.Dy() != line {
				t.Errorf("%d×: the title %s is at y %d to %d, want %d and %d high", scale, title, r.Min.Y, r.Max.Y, titleY, line)
			}
			if c == wlSymbol && r.Min.X != px(16) {
				t.Errorf("%d×: Symbol starts at %d, want %d", scale, r.Min.X, px(16))
			}
			if c != wlSymbol && r.Max.X != e[c+1]-px(16) {
				t.Errorf("%d×: %s ends at %d, want 16 dp before its column's edge at %d", scale, title, r.Max.X, e[c+1])
			}
			want("the title's button "+title, at(button(t, ts.w, title)), r)
		}

		// The rows: 30 apart from 76 under the panel's top, the symbol 16 from the left in the middle of
		// the 29 under the row's line, the numbers ending 8 before their columns' edges.
		top := px(48 + 28)
		for i, tk := range []string{"BTCUSDT", "ETHUSDT", "AAPL"} {
			r, _ := findIn(ts.w, side, tk)
			r = at(r)
			y := top + i*px(30) + px(1) + (px(29)-line)/2
			if r.Min != image.Pt(px(16), y) || r.Dy() != line {
				t.Errorf("%d×: %s is at %v, want (%d,%d) and %d high", scale, tk, r, px(16), y, line)
			}
		}
		for text, col := range map[string]int{"47,000.00": wlLast, "−959.18": wlChg, "−2.00%": wlPct, "350.00": wlLast, "5.00%": wlPct} {
			r, ok := findIn(ts.w, side, text)
			if !ok || at(r).Max.X != e[col+1]-px(8) {
				t.Errorf("%d×: %s ends at %d (%v), want 8 dp before %d", scale, text, at(r).Max.X, ok, e[col+1])
			}
		}
		if e[wlCols] != side.Dx() {
			t.Errorf("%d×: the last column ends at %d, the panel at %d", scale, e[wlCols], side.Dx())
		}

		// The remove button: 22 square, 6 from the row's right edge, in the middle of the row's 29.
		ts.w.Move(centre(ts.rowOf(t, "ETHUSDT")))
		rowTop := top + px(30)
		want("the remove button", at(button(t, ts.w, "Remove ETHUSDT")),
			image.Rect(side.Dx()-px(6+22), rowTop+px(1)+(line-px(22))/2+(px(29)-line)/2, side.Dx()-px(6), rowTop+px(1)+(line-px(22))/2+(px(29)-line)/2+px(22)))

		// Sorted: the button that undoes it is 18 × 24 at the titles' right end, 2 under their top.
		press(t, ts.w, "Chg")
		ts.w.Frame()
		want("the reset button", at(button(t, ts.w, ts.watchlist.reset.Tip.Name)), image.Rect(side.Dx()-px(18), px(48+2), side.Dx(), px(48+2+24)))

		// The menu: under the name's button, 2 lower, 210 wide at least.
		ts.openListMenu(t)
		ts.w.Frame()
		m, b := ts.watchlist.menu.Rect(), button(t, ts.w, "Main")
		if m.Min != image.Pt(b.Min.X, b.Max.Y+px(2)) || m.Dx() < px(210) {
			t.Errorf("%d×: the menu is at %v, want it at (%d,%d) and %d wide at least", scale, m, b.Min.X, b.Max.Y+px(2), px(210))
		}
	}
}

// The name is cut off where + starts, in a panel as narrow as it gets.
func TestALongListName(t *testing.T) {
	ts := openTestShell(t, `{"watchlists":{"A list with a very long name that has no room":["US:AAPL"]}}`, &memPrefs{b: []byte(`{"sideW":200}`)}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	name := button(t, ts.w, "A list with a very long name that has no room")
	add := button(t, ts.w, "Add symbol")
	if name.Max.X > add.Min.X-wlNameLeft || name.Dx() < 100 {
		t.Errorf("the name's button is at %v and + at %v", name, add)
	}
}

// Numbers that leave the symbols too little room cost the Chg column, which comes back with the room.
func TestLongNumbersLeaveTheSymbolsRoom(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	side := ts.regions.side
	ts.setQuotes(map[string]Quote{"BINANCE:BTCUSDT": quote(47884.32, 3.14), "BINANCE:ETHUSDT": quote(0.00002314, -10.36)})
	ts.w.Frame()
	if _, ok := findIn(ts.w, side, "Chg"); ok {
		t.Error("the Chg column is there with prices of eight decimals in a panel of 300")
	}
	for _, text := range []string{"Symbol", "Last", "Chg%", "ETHUSDT", "0.00002314", "−10.36%", "47,884.32"} {
		if _, ok := findIn(ts.w, side, text); !ok {
			t.Errorf("the panel doesn't show %s", text)
		}
	}
	if _, ok := findIn(ts.w, side, "−0.00000267"); ok {
		t.Error("the change is drawn without its column")
	}
	if e := ts.watchlist.table.Edges(); len(e) != 4 || e[1] < wlSymbolRoom {
		t.Errorf("the columns are %v, want three and %d for the symbols at least", e, wlSymbolRoom)
	}
	// With shorter numbers it is back.
	ts.setQuotes(map[string]Quote{"BINANCE:BTCUSDT": quote(470, -2), "BINANCE:ETHUSDT": quote(15, 1), "US:AAPL": quote(35, 5)})
	ts.w.Frame()
	if _, ok := findIn(ts.w, side, "Chg"); !ok {
		t.Error("the Chg column didn't come back")
	}
	if e := ts.watchlist.table.Edges(); len(e) != 5 {
		t.Errorf("the columns are %v, want four", e)
	}
}

// The name's button opens the list menu and closes it again, and the menu's entries that need a list are
// off in a state that has none.
func TestTheNameButtonTogglesTheMenu(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	ts.openListMenu(t)
	ts.w.Click(centre(button(t, ts.w, "Main")))
	ts.w.Frame()
	if ts.watchlist.menu.IsOpen(&ts.host) {
		t.Error("a second click on the name's button left the menu open")
	}
	ts.openListMenu(t)
	ts.w.Press(key.NameEscape, 0)
	if ts.watchlist.menu.IsOpen(&ts.host) {
		t.Error("Esc left the menu open")
	}

	ts = watchShell(t, `{"watchlists":{}}`, 1)
	ts.openListMenu(t)
	for _, it := range ts.watchlist.menu.Items {
		if want := it.Label != "" && it.Label != "Create new list…" && it.Label != wlAllLists; it.Disabled != want {
			t.Errorf("without a list, %q is disabled: %v", it.Label, it.Disabled)
		}
	}
}

// Every typed symbol is looked up and added, in the order they were entered, also when an earlier lookup
// is still running as the next one is entered. One that fails says so and doesn't hold up the rest.
func TestTypedSymbolsLandInOrder(t *testing.T) {
	ts := searchShellOn(t, `{"watchlists":{"Main":["US:AAPL"]}}`, image.Pt(1280, 800), 1, nil)
	gate := make(chan struct{})
	ts.data.mu.Lock()
	ts.data.resolve = func(raw string) (string, error) {
		switch raw {
		case "AAA":
			<-gate
		case "BAD":
			return "", errors.New("no data source knows BAD")
		}
		return "US:" + raw, nil
	}
	ts.data.mu.Unlock()
	ts.w.Click(centre(button(t, ts.w, "Add symbol")))
	enter := func(text string) {
		ts.w.Type(text)
		ts.awaitSearch(t)
		ts.w.Press(key.NameReturn, 0)
		ts.w.Frame()
	}
	enter("aaa")
	enter("bad")
	enter("bbb")
	// BBB's lookup ends while AAA's waits: nothing is added before AAA.
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		ts.data.mu.Lock()
		n := len(ts.data.resolved)
		ts.data.mu.Unlock()
		if n == 3 {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("Resolve was asked %d times, want 3", n)
		}
	}
	time.Sleep(20 * time.Millisecond)
	ts.w.Frame()
	if got := ts.listOf("Main"); got != nil && len(got) != 1 {
		t.Errorf("before the first lookup ended the list is %q", got)
	}
	if n := ts.watchlist.resolves.pending(); n != 3 {
		t.Errorf("%d lookups are waiting, want 3", n)
	}
	close(gate)
	ts.awaitResolve(t)
	if got, want := ts.listOf("Main"), []string{"US:AAPL", "US:AAA", "US:BBB"}; !slices.Equal(got, want) {
		t.Errorf("the list is %q, want %q", got, want)
	}
	if _, ok := ts.w.Find("no data source knows BAD"); !ok {
		t.Error("the lookup that failed has no toast")
	}
}

// Enter in the dialog that asks before a delete is Cancel.
func TestEnterDoesNotDelete(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	for _, entry := range []string{"Delete list", "Clear list"} {
		ts.pickList(t, entry)
		ts.w.Frame()
		ts.w.Press(key.NameReturn, 0)
		ts.w.Frame()
		ts.w.Frame()
		if ts.watchlist.confirm.dialog.IsOpen(&ts.host) {
			t.Errorf("%s: Enter left the dialog open", entry)
		}
		if got := ts.listNames(); !slices.Equal(got, []string{"Main", "Swing"}) || len(ts.listOf("Main")) != 3 {
			t.Errorf("%s: Enter changed the lists to %q, Main to %q", entry, got, ts.listOf("Main"))
		}
	}
}

// The Chg column goes when the symbols have under 72 dp and comes back only with 16 more, so a price
// that ticks between two lengths at the edge doesn't make it come and go.
func TestTheChgColumnDoesNotFlicker(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	wl := &ts.watchlist
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	wl.widths = [wlCols]int{0, 80, 80, 60}
	wl.names = 0 // the least room counts here, not a ticker's (TestTheWholeTickerIsShown)
	for _, tc := range []struct {
		width int
		noChg bool
	}{
		{300, false}, // 80 for the symbols
		{291, true},  // 71
		{292, true},  // 72: not enough to come back
		{300, true},  // 80
		{301, false}, // 81: a digit's box more
		{292, false}, // 72: enough to stay
	} {
		wl.fit(gtx, tc.width)
		if wl.noChg != tc.noChg || len(wl.table.Cols) != map[bool]int{true: 3, false: 4}[tc.noChg] {
			t.Errorf("in a panel of %d, Chg is left out: %v (%d columns), want %v", tc.width, wl.noChg, len(wl.table.Cols), tc.noChg)
		}
	}
}

// Tab goes through the panel's head and titles in reading order: the list's name, +, then Symbol, Last,
// Chg, Chg% and the button that undoes the sorting.
func TestThePanelsTabOrder(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	ts.setQuotes(map[string]Quote{"BINANCE:BTCUSDT": quote(47000, -2)})
	press(t, ts.w, "Last") // sorted, so that the reset button is there
	press(t, ts.w, "Last")
	wl := &ts.watchlist
	focused := func() string {
		switch {
		case wl.name.Focused():
			return "name"
		case wl.add.Focused():
			return "+"
		case wl.reset.Focused():
			return "reset"
		}
		for c := range wl.titles {
			if wl.titles[c].Focused() {
				return wlTitles[c]
			}
		}
		return ""
	}
	for range 60 {
		if focused() == "name" {
			break
		}
		ts.w.Press(key.NameTab, 0)
	}
	if focused() != "name" {
		t.Fatal("Tab never reached the list's name")
	}
	var got []string
	for range 6 {
		ts.w.Press(key.NameTab, 0)
		got = append(got, focused())
	}
	if want := []string{"+", "Symbol", "Last", "Chg", "Chg%", "reset"}; !slices.Equal(got, want) {
		t.Errorf("after the list's name Tab goes to %q, want %q", got, want)
	}
}

// The Add symbol dialog opened from + with the keyboard gives the focus back to + when Esc closes it.
func TestAddSymbolGivesTheFocusBack(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	for range 60 {
		if ts.watchlist.add.Focused() {
			break
		}
		ts.w.Press(key.NameTab, 0)
	}
	if !ts.watchlist.add.Focused() {
		t.Fatal("Tab never reached +")
	}
	ts.w.Press(key.NameReturn, 0)
	if !ts.search.dialog.IsOpen(&ts.host) {
		t.Fatal("Enter on + didn't open Add symbol")
	}
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	if ts.search.dialog.IsOpen(&ts.host) {
		t.Fatal("Esc didn't close the dialog")
	}
	if !ts.watchlist.add.Focused() {
		t.Error("after Esc the focus isn't back on +")
	}
}

// Next to long numbers a ticker is cut off where its column ends and keeps every letter that has room there: it
// isn't written with a "…".
func TestATickerIsCutOffWithoutDots(t *testing.T) {
	const spread = "SPREAD:BINANCE:1000SATSUSDT / BINANCE:ETHUSDT"
	const name = "1000SATSUSDT/ETHUSDT"
	ts := watchShell(t, `{"watchlists":{"Main":["`+spread+`","FX:EURUSD"]}}`, 1)
	whole, ok := findIn(ts.w, ts.rowOf(t, name), name)
	if !ok {
		t.Fatal("no ticker")
	}
	ts.setQuotes(map[string]Quote{spread: quote(147467.05, 1), "FX:EURUSD": quote(1.08695, -0.06)})
	ts.w.Frame()
	last, _ := findIn(ts.w, ts.rowOf(t, name), "147,467.05")
	got, _ := findIn(ts.w, ts.rowOf(t, name), name)
	if last.Min.X >= whole.Max.X {
		t.Fatalf("the ticker has room: it ends at %d and the price starts at %d", whole.Max.X, last.Min.X)
	}
	if got != whole {
		t.Errorf("the ticker is %v, with room it is %v", got, whole)
	}
}

// A row names its symbol by its whole ticker beside every column, as tradingview.com's 300 px panel does for
// BTCUSDT beside a five-digit price (measured 21 Dec 2026): at a scale of 1.25 a five-digit price left
// "BTCUSDT" 77 px of its 85, and the row read "BTCUSD". A change of four digits, as BTC's often is, keeps Chg.
func TestTheWholeTickerIsShown(t *testing.T) {
	for _, chg := range []float64{-1.44, -3.14} { // −670.18 and −1,485.66 of 45,870.41
		for _, scale := range []float32{1, 1.25, 1.75, 2} {
			if chg == -3.14 && scale != 1 && scale != 2 {
				// Inter's hinted ticker grows faster than the scale: at 1.25 and 1.75 BTCUSDT is 3 to 4 px short
				// beside a four-digit change, and Chg is left out there rather than the ticker cut.
				continue
			}
			ts := openTestShell(t, twoLists, &memPrefs{}, image.Pt(int(1280*scale), int(800*scale)), scale)
			waitForLoad(t, ts.Shell, ts.w, ts.data)
			ts.setQuotes(map[string]Quote{"BINANCE:BTCUSDT": quote(45870.41, chg), "BINANCE:ETHUSDT": quote(1517.8, -1.49), "US:AAPL": quote(337.76, 2.75)})
			ts.w.Frame()
			row := ts.rowOf(t, "BTCUSDT")
			name, ok := findIn(ts.w, row, "BTCUSDT")
			price, ok2 := findIn(ts.w, row, "45,870.41")
			if !ok || !ok2 {
				t.Fatalf("change %v, scale %v: no ticker or price", chg, scale)
			}
			if cut := price.Min.X - int(wlNameGap*scale); name.Max.X > cut {
				t.Errorf("change %v, scale %v: the ticker ends at %d and is cut at %d", chg, scale, name.Max.X, cut)
			}
			if ts.watchlist.noChg {
				t.Errorf("change %v, scale %v: Chg is left out, with the columns at %v", chg, scale, ts.watchlist.table.Edges())
			}
		}
	}
}

// A ticker too long for the panel beside every column has Chg left out, as the last resort.
func TestALongTickerHasChgLeftOut(t *testing.T) {
	const spread = "SPREAD:BINANCE:1000SATSUSDT / BINANCE:ETHUSDT"
	ts := watchShell(t, `{"watchlists":{"Main":["`+spread+`","BINANCE:BTCUSDT"]}}`, 1)
	ts.setQuotes(map[string]Quote{spread: quote(0.0000123, 1), "BINANCE:BTCUSDT": quote(45870.41, -1.44)})
	ts.w.Frame()
	if !ts.watchlist.noChg {
		t.Errorf("Chg is there with %q, the columns at %v", "1000SATSUSDT/ETHUSDT", ts.watchlist.table.Edges())
	}
}
