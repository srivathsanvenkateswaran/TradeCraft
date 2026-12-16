package shell

import (
	"slices"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/state"
)

// wlMenuLabels is the row menu's items, a line as "-" and a submenu's rows after its row's label as "›".
func wlMenuLabels(items []kit.MenuItem) []string {
	var out []string
	for _, it := range items {
		switch {
		case len(it.Discs) > 0:
			out = append(out, "discs")
		case it.Label == "":
			out = append(out, "-")
		case len(it.Sub) > 0:
			out = append(out, it.Label+" ›")
		default:
			out = append(out, it.Label)
		}
	}
	return out
}

// wlPickRowMenu picks the row menu's item called label, or row sub of its submenu when sub isn't "". "Flag
// colour" is the row of discs, and sub the disc's name.
func (ts *testShell) wlPickRowMenu(t *testing.T, label, sub string) {
	t.Helper()
	w := &ts.watchlist.rowMenu
	i := slices.IndexFunc(w.menu.Items, func(it kit.MenuItem) bool { return it.Label == label })
	if label == "Flag colour" {
		i = slices.IndexFunc(w.menu.Items, func(it kit.MenuItem) bool { return len(it.Discs) > 0 })
		if i < 0 {
			t.Fatalf("the row menu has no row of discs: %q", wlMenuLabels(w.menu.Items))
		}
		j := slices.Index(w.menu.Items[i].DiscNames, sub)
		if j < 0 {
			t.Fatalf("the discs have no %q: %q", sub, w.menu.Items[i].DiscNames)
		}
		w.menu.Close(&ts.host)
		w.woven.pickSub(i, j)
		ts.w.Frame()
		return
	}
	if i < 0 {
		t.Fatalf("the row menu has no %q: %q", label, wlMenuLabels(w.menu.Items))
	}
	// As a pick does: the menu closes, then the row does what it is for.
	w.menu.Close(&ts.host)
	if sub == "" {
		w.woven.pick(i)
	} else {
		j := slices.IndexFunc(w.menu.Items[i].Sub, func(it kit.MenuItem) bool { return it.Label == sub })
		if j < 0 {
			t.Fatalf("%q has no %q", label, sub)
		}
		w.woven.pickSub(i, j)
	}
	ts.w.Frame()
}

// wlCountUpdates counts the state's changes that touch key from now on.
func wlCountUpdates(t *testing.T, ts *testShell, key string) *int {
	n := new(int)
	cancel := ts.store.Subscribe(func(c state.Change) {
		if slices.Contains(c.Keys, key) {
			*n++
		}
	})
	t.Cleanup(cancel)
	return n
}

// The row's menu has H7's rows in their order, 252 wide with rows of 32, and under Flag tradingview.com's row
// of seven discs (measurements 6.2 and 48.3); Add note isn't there.
func TestTheRowMenusRowsInOrder(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	ts.rightClickWatchRow(2) // AAPL
	m := &ts.watchlist.rowMenu.menu
	if !m.IsOpen(&ts.host) || m.MinWidth != wlRowMenuWidth {
		t.Fatalf("the menu is open %v, %v wide", m.IsOpen(&ts.host), m.MinWidth)
	}
	want := []string{"Flag/Unflag AAPL", "discs", "-", "Add AAPL to watchlist ›", "Add AAPL to compare", "-", "Add section…", "Add symbol"}
	if got := wlMenuLabels(m.Items); !slices.Equal(got, want) {
		t.Errorf("the menu has %q, want %q", got, want)
	}
	if k := m.Items[0].Keys; k.Mods != key.ModAlt || k.Key != "↵" {
		t.Errorf("Flag's keys are %+v, want ⌥↵", k)
	}
	colours := m.Items[1].DiscNames
	if len(m.Items[1].Discs) != 7 || m.Items[1].Disc != 0 {
		t.Errorf("the row has %d discs with number %d chosen, want seven and none for an unflagged symbol", len(m.Items[1].Discs), m.Items[1].Disc)
	}
	// tradingview.com's order and discs (measurements 48), the same in both themes.
	for i, want := range []string{"#ff5252", "#2979ff", "#81c784", "#fbc02d", "#ba68c8", "#00e5ff", "#f48fb1"} {
		if wlFlagColours[i].col != theme.Hex(want) {
			t.Errorf("the colour %s is %v, want %s", wlFlagColours[i].name, wlFlagColours[i].col, want)
		}
	}
	// The fourth disc is drawn yellow, so it is called Yellow; it keeps the id "orange" the state already
	// has its flags under.
	if !slices.Equal(colours, []string{"Red", "Blue", "Green", "Yellow", "Purple", "Cyan", "Pink"}) {
		t.Errorf("the colours are %q", colours)
	}
	if c, ok := wlFlagColourOf("orange"); !ok || c.name != "Yellow" || c.col != theme.Hex("#fbc02d") {
		t.Errorf("the stored id orange is %+v, want the Yellow disc", c)
	}
	for i, col := range m.Items[1].Discs {
		if col != wlFlagColours[i].col {
			t.Errorf("disc %d is %v, want %s's %v", i, col, wlFlagColours[i].name, wlFlagColours[i].col)
		}
	}
	// A click on a disc flags the symbol in its colour, and the menu then shows it chosen.
	blue, ok := ts.w.FindButton("Blue")
	if !ok {
		t.Fatal("the menu has no disc Blue")
	}
	ts.w.Click(centre(blue))
	ts.w.Frame()
	if got := ts.wlFlagsOf("blue"); m.IsOpen(&ts.host) || !slices.Equal(got, []string{"US:AAPL"}) {
		t.Fatalf("after a click on Blue the menu is open %v and blue has %q", m.IsOpen(&ts.host), got)
	}
	ts.rightClickWatchRow(2)
	if got := m.Items[1].Disc; got != 2 {
		t.Errorf("with AAPL flagged blue the chosen disc is number %d, want 2", got)
	}
	if subs := wlMenuLabels(m.Items[3].Sub); !slices.Equal(subs, []string{"Main", "Swing"}) {
		t.Errorf("Add to watchlist's lists are %q", subs)
	}
}

// Flagging two symbols is one change of the state.
func TestFlagIsOneUpdate(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	n := wlCountUpdates(t, ts, "watchlistFlags")
	ts.setFlag([]string{"US:AAPL", "BINANCE:ETHUSDT"}, "blue")
	ts.w.Frame()
	if *n != 1 {
		t.Errorf("%d changes, want 1", *n)
	}
	if got := ts.wlFlagsOf("blue"); !slices.Equal(got, []string{"US:AAPL", "BINANCE:ETHUSDT"}) {
		t.Errorf("blue has %q", got)
	}
	// Another colour moves them: a symbol has one flag.
	ts.setFlag([]string{"US:AAPL"}, "green")
	if got := ts.wlFlagsOf("blue"); !slices.Equal(got, []string{"BINANCE:ETHUSDT"}) {
		t.Errorf("blue has %q after AAPL went green", got)
	}
	ts.setFlag([]string{"US:AAPL"}, "")
	if got := ts.wlFlagsOf("green"); len(got) != 0 {
		t.Errorf("green has %q after unflagging", got)
	}
}

// wlFlagsOf is the state's symbols flagged colour.
func (ts *testShell) wlFlagsOf(colour string) (out []string) {
	ts.store.View(func(st *state.State) { out = slices.Clone(st.WatchlistFlags[colour]) })
	return out
}

// ⌥↵ flags the selected rows in the colour used last (red at first, P), or the chart's symbol's row; again, it
// unflags them.
func TestOptionEnterFlags(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	ts.w.Press(key.NameReturn, key.ModAlt)
	ts.w.Frame()
	if got := ts.wlFlagsOf("red"); !slices.Equal(got, []string{"BINANCE:BTCUSDT"}) {
		t.Fatalf("⌥↵ flagged %q red", got)
	}
	ts.w.Press(key.NameReturn, key.ModAlt)
	ts.w.Frame()
	if got := ts.wlFlagsOf("red"); len(got) != 0 {
		t.Errorf("a second ⌥↵ left %q red", got)
	}
	// The colour picked last is the next flag's.
	ts.rightClickWatchRow(1)
	ts.wlPickRowMenu(t, "Flag colour", "Purple")
	r := ts.rowOf(t, "AAPL")
	ts.w.ClickWith(float32(r.Min.X+40), float32(r.Min.Y+10), key.ModCommand) // the tests' shell is on a Mac (GOOS darwin): ⌘
	ts.w.Frame()
	ts.w.Press(key.NameReturn, key.ModAlt)
	ts.w.Frame()
	if got := ts.wlFlagsOf("purple"); !slices.Equal(got, []string{"BINANCE:ETHUSDT", "US:AAPL"}) {
		t.Errorf("purple has %q", got)
	}
}

// A flag is the symbol's, not the list's: its row in another list has it too.
func TestAFlagFollowsTheSymbol(t *testing.T) {
	ts := watchShell(t, `{"watchlists":{"Main":["US:AAPL","US:NVDA"],"Swing":["US:NVDA"]},"activeWatchlist":"Main","watchlistShowAll":true}`, 1)
	ts.setFlag([]string{"US:NVDA"}, "green")
	ts.w.Frame()
	if n := ts.wlFlagMarks("Green flag"); n != 2 {
		t.Errorf("%d rows have NVDA's flag, want both", n)
	}
}

// wlFlagMarks is how many flag marks called name are on screen.
func (ts *testShell) wlFlagMarks(name string) int {
	n := 0
	for _, x := range ts.w.Texts() {
		if x.Text == name {
			n++
		}
	}
	return n
}

// A flagged row has a mark at its left, before the symbol, of 12 (P).
func TestTheFlagsMark(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	ts.setFlag([]string{"US:AAPL"}, "red")
	ts.w.Frame()
	row := ts.rowOf(t, "AAPL")
	mark, ok := findIn(ts.w, row, "Red flag")
	if !ok {
		t.Fatal("AAPL's row has no flag")
	}
	if mark.Dx() != wlFlagMark || mark.Min.X < row.Min.X || mark.Max.X > row.Min.X+wlSymbolLeft {
		t.Errorf("the mark is at %v in the row %v", mark, row)
	}
	if ts.wlFlagMarks("Red flag") != 1 {
		t.Error("another row has a flag")
	}
}

// Each colour that has a flag is a list in the list menu, after the lists; picking it shows its symbols.
func TestFlaggedListsInTheListMenu(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	ts.setFlag([]string{"US:NVDA", "US:AAPL"}, "red")
	ts.w.Frame()
	ts.toggleWatchMenu()
	ts.w.Frame()
	got := ts.menuLabels()
	if i := slices.Index(got, "Red list"); i < 0 || i < slices.Index(got, "Swing") {
		t.Fatalf("the menu is %q", got)
	}
	if slices.Contains(got, "Blue list") {
		t.Errorf("a colour without flags is a list: %q", got)
	}
	i := slices.IndexFunc(ts.watchlist.menu.Items, func(it kit.MenuItem) bool { return it.Label == "Red list" })
	ts.watchlist.woven.pick(i)
	ts.watchlist.menu.Close(&ts.host)
	ts.w.Frame()
	if got := ts.tickers(); !slices.Equal(got, []string{"NVDA", "AAPL"}) {
		t.Errorf("the red list shows %q", got)
	}
	if _, ok := ts.w.Find("Red list"); !ok {
		t.Error("the head doesn't name the red list")
	}
}

// A flagged list whose last flag goes away isn't shown any more: the panel shows the lists again (P).
func TestAnEmptiedFlaggedListGoes(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	ts.setFlag([]string{"US:NVDA"}, "red")
	ts.w.Frame()
	ts.showFlagged("red")
	ts.w.Frame()
	ts.setFlag([]string{"US:NVDA"}, "")
	ts.w.Frame()
	ts.w.Frame()
	if _, ok := ts.w.Find("Red list"); ok || ts.watchlist.flagShown != "" {
		t.Error("the emptied red list is still shown")
	}
	if got := ts.tickers(); !slices.Contains(got, "AAPL") {
		t.Errorf("the panel shows %q, not the lists", got)
	}
}

// Add X to watchlist has every list; a pick adds the symbol there in one change.
func TestAddToWatchlistSubmenu(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	n := wlCountUpdates(t, ts, "watchlists")
	ts.rightClickWatchRow(2)
	ts.wlPickRowMenu(t, "Add AAPL to watchlist", "Swing")
	if got := ts.listOf("Swing"); !slices.Equal(got, []string{"BINANCE:DOGEUSDT", "US:NVDA", "US:AAPL"}) {
		t.Errorf("Swing is %q", got)
	}
	if *n != 1 {
		t.Errorf("%d changes, want 1", *n)
	}
}

// Add X to compare compares the symbol on the active chart, in percent, as the Compare dialog does.
func TestAddToCompare(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	ts.rightClickWatchRow(2)
	ts.wlPickRowMenu(t, "Add AAPL to compare", "")
	if !slices.Contains(ts.cur().shown.Compares, "US:AAPL") {
		t.Errorf("the chart compares %q", ts.cur().shown.Compares)
	}
}

// The rows a right click or ⌘ and a click selected have section 6.4's fill; a plain click forgets them.
func TestTheSelectedRowsFill(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	ts.rightClickWatchRow(1)
	if !ts.watchChosen("ETHUSDT") || ts.watchChosen("AAPL") {
		t.Errorf("the right click chose %v", ts.watchlist.chosen)
	}
	ts.watchlist.rowMenu.menu.Close(&ts.host)
	ts.w.Frame()
	if ts.watchChosen("ETHUSDT") {
		t.Error("the right-clicked row stays selected after its menu")
	}
	for _, tk := range []string{"ETHUSDT", "AAPL"} {
		r := ts.rowOf(t, tk)
		ts.w.ClickWith(float32(r.Min.X+40), float32(r.Min.Y+10), key.ModCommand) // the tests' shell is on a Mac (GOOS darwin): ⌘
		ts.w.Frame()
	}
	if !ts.watchChosen("ETHUSDT") || !ts.watchChosen("AAPL") || ts.cur().shown.Symbol != "BINANCE:BTCUSDT" {
		t.Errorf("⌘ and clicks chose %v and showed %s", ts.watchlist.chosen, ts.cur().shown.Symbol)
	}
	if ts.watchlist.table.SelectedFill != ts.th.RowSelected || ts.th.RowSelected != theme.Hex("#142e61") {
		t.Errorf("the fill is %v", ts.watchlist.table.SelectedFill)
	}
	ts.rightClickWatchRow(1)
	if got := ts.watchlist.rowMenu.ctx.Rows; !slices.Equal(got, []string{"BINANCE:ETHUSDT", "US:AAPL"}) {
		t.Errorf("the menu acts on %q", got)
	}
	if got := ts.watchlist.rowMenu.menu.Items[0].Label; got != "Flag/Unflag 2 symbols" {
		t.Errorf("the first row is %q", got)
	}
	ts.watchlist.rowMenu.menu.Close(&ts.host)
	ts.w.Frame()
	r := ts.rowOf(t, "AAPL")
	ts.w.Click(float32(r.Min.X+40), float32(r.Min.Y+10))
	ts.w.Frame()
	if len(ts.watchlist.chosen) != 0 {
		t.Errorf("a plain click left %v chosen", ts.watchlist.chosen)
	}
}

// watchChosen is whether the row of ticker is among the selected ones.
func (ts *testShell) watchChosen(ticker string) bool {
	for _, r := range ts.watchlist.rows {
		if r.ticker == ticker && ts.watchlist.chosen[wlChosenKey{r.list, r.sym}] {
			return true
		}
	}
	return false
}
