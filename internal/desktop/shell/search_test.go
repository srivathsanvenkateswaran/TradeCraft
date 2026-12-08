package shell

import (
	"context"
	"errors"
	"image"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/state"
)

// ethResults is what the test data finds for ETH.
var ethResults = []Symbol{
	{ID: "BINANCE:ETHUSDT", Name: "Ethereum / TetherUS", Type: "crypto", Exchange: "Binance"},
	{ID: "COINBASE:ETHUSD", Name: "Ethereum / US Dollar", Type: "crypto", Exchange: "Coinbase"},
	{ID: "NASDAQ:ETHA", Name: "iShares Ethereum Trust ETF", Type: "fund", Exchange: "Nasdaq"},
	{ID: "KRAKEN:ETHEUR", Name: "Ethereum / Euro", Type: "crypto", Exchange: "Kraken"},
	{ID: "YAHOO:ETH-USD", Name: "Ethereum USD", Type: "crypto", Exchange: "Yahoo"},
}

// searchShell is a shell of size px at scale with its first chart on screen, whose data finds what table has
// for a text and nothing else.
func searchShell(t *testing.T, size image.Point, scale float32, table map[string][]Symbol) *testShell {
	t.Helper()
	return searchShellOn(t, "", size, scale, table)
}

// searchShellOn is searchShell on a state.json of stateJSON.
func searchShellOn(t *testing.T, stateJSON string, size image.Point, scale float32, table map[string][]Symbol) *testShell {
	t.Helper()
	ts := openTestShell(t, stateJSON, &memPrefs{}, size, scale)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.data.mu.Lock()
	ts.data.search = func(_ context.Context, q string) ([]Symbol, error) { return table[q], nil }
	ts.data.mu.Unlock()
	return ts
}

// searches is what Search was asked for so far.
func (ts *testShell) searches() []string {
	ts.data.mu.Lock()
	defer ts.data.mu.Unlock()
	return slices.Clone(ts.data.searched)
}

// searchOpen is whether symbol search is open.
func (ts *testShell) searchOpen() bool { return ts.search.dialog.IsOpen(&ts.host) }

// typing is whether a text field had the keyboard at the start of a frame that it lays out.
func (ts *testShell) typing() bool {
	var at bool
	ts.under = func(gtx layout.Context) { at = ts.focus.Typing(gtx) }
	ts.w.Frame()
	ts.under = nil
	return at
}

// awaitSearch lets the pause pass, waits until the search in flight has woken the window, and lays out the
// frame that shows its result.
func (ts *testShell) awaitSearch(t *testing.T) {
	t.Helper()
	ts.w.Advance(searchPause)
	for ts.search.runs.Pending() != "" {
		select {
		case <-ts.data.woke:
		case <-time.After(5 * time.Second):
			t.Fatal("the search didn't wake the window")
		}
	}
	ts.w.Frame()
}

// openTyped opens symbol search with the symbol button, types text over the symbol and waits for its
// results.
func (ts *testShell) openTyped(t *testing.T, text string) {
	t.Helper()
	press(t, ts.w, ticker(ts.shown.Symbol))
	ts.awaitSearch(t)
	ts.w.Type(text)
	ts.awaitSearch(t)
}

// rowAt is where row i of the list is, in px of the window, as long as the list isn't scrolled.
func (ts *testShell) rowAt(i int, scale int) image.Rectangle {
	card := ts.search.dialog.Rect()
	top := card.Min.Y + scale*(searchFieldTop+searchFieldH+searchFieldBottom+searchListGap+searchListTop+i*searchRowH)
	return image.Rect(card.Min.X, top, card.Max.X, top+scale*searchRowH)
}

// symbolOf is the symbol of the pane on screen in the state.
func (ts *testShell) symbolOf() string {
	sym := ""
	ts.store.View(func(st *state.State) {
		if p := activePane(st); p >= 0 && st.Panes[p].Symbol != nil {
			sym = *st.Panes[p].Symbol
		}
	})
	return sym
}

func TestSearchOpensFromTheSymbolButton(t *testing.T) {
	btc := []Symbol{{ID: "BINANCE:BTCUSDT", Name: "Bitcoin / TetherUS", Type: "crypto", Exchange: "Binance"}}
	ts := searchShell(t, image.Pt(1280, 800), 1, map[string][]Symbol{"BTCUSDT": btc})
	press(t, ts.w, "BTCUSDT")
	if !ts.searchOpen() {
		t.Fatal("a click on the symbol button didn't open symbol search")
	}
	if _, ok := ts.w.Find("Symbol search"); !ok {
		t.Error("the dialog has no title for screen readers")
	}
	if !ts.typing() {
		t.Error("the field doesn't have the keyboard")
	}
	// As on tradingview.com: the symbol on the chart, selected, and its results at once.
	if got := ts.search.field.Text(); got != "BTCUSDT" {
		t.Errorf("the field has %q", got)
	}
	ts.awaitSearch(t)
	if got := ts.searches(); !slices.Equal(got, []string{"BTCUSDT"}) {
		t.Errorf("searched for %q", got)
	}
	if _, ok := ts.w.Find("Bitcoin / TetherUS"); !ok {
		t.Error("its result isn't shown")
	}
	ts.w.Type("e")
	if got := ts.search.field.Text(); got != "E" {
		t.Errorf("typing e over the selected symbol gives %q", got)
	}
}

func TestSearchRunsAfterAPause(t *testing.T) {
	ts := searchShell(t, image.Pt(1280, 800), 1, map[string][]Symbol{"ETH": ethResults})
	ts.openSearch("Symbol search", "", nil, nil)
	ts.w.Frame()
	// Three keys 10 ms apart: each one starts the pause again.
	for _, r := range "eth" {
		ts.w.Type(string(r))
		ts.w.Advance(searchPause / 2)
	}
	if got := ts.searches(); len(got) > 0 {
		t.Fatalf("searched for %q before the pause had passed", got)
	}
	ts.w.Advance(searchPause/2 - time.Millisecond)
	if got := ts.searches(); len(got) > 0 {
		t.Fatalf("searched for %q a millisecond before the pause had passed", got)
	}
	ts.awaitSearch(t)
	if got := ts.searches(); !slices.Equal(got, []string{"ETH"}) {
		t.Errorf("after the pause the searches were %q", got)
	}
	if _, ok := ts.w.Find("Ethereum / TetherUS"); !ok {
		t.Error("the results aren't shown")
	}
}

func TestStaleResultsAreDropped(t *testing.T) {
	ts := searchShell(t, image.Pt(1280, 800), 1, nil)
	release := make(chan struct{})
	ts.data.mu.Lock()
	ts.data.search = func(_ context.Context, q string) ([]Symbol, error) {
		if q == "ET" {
			<-release // answers late, after the field has changed
			return []Symbol{{ID: "BINANCE:ETCUSDT", Name: "Ethereum Classic", Type: "crypto", Exchange: "Binance"}}, nil
		}
		return ethResults, nil
	}
	ts.data.mu.Unlock()
	ts.openSearch("Symbol search", "", nil, nil)
	ts.w.Frame()
	ts.w.Type("et")
	ts.w.Advance(searchPause) // the search for ET starts
	ts.w.Type("h")            // the field says ETH, whose search waits for the pause
	close(release)
	for ts.search.runs.Pending() != "" {
		select {
		case <-ts.data.woke:
		case <-time.After(5 * time.Second):
			t.Fatal("the late result didn't wake the window")
		}
	}
	ts.w.Frame() // the result for ET is there to be taken
	if _, ok := ts.w.Find("Ethereum Classic"); ok {
		t.Error("the results for ET are shown while the field says ETH")
	}
	ts.awaitSearch(t)
	if _, ok := ts.w.Find("Ethereum / TetherUS"); !ok {
		t.Error("the results for ETH aren't shown")
	}
	if _, ok := ts.w.Find("Ethereum Classic"); ok {
		t.Error("the results for ET came back")
	}
}

func TestRows(t *testing.T) {
	for _, scale := range []int{1, 2} {
		ts := searchShell(t, image.Pt(1280*scale, 800*scale), float32(scale), map[string][]Symbol{"ETH": ethResults})
		ts.openTyped(t, "eth")
		px := func(dp int) int { return dp * scale }
		row := ts.rowAt(0, scale)
		// The ticker on top, the name under it, the type's pill after the name and the exchange at the right.
		// The ticker's line is the kit's of 16 sp in the middle of TradingView's 24 dp.
		gtx := layout.Context{Metric: unit.Metric{PxPerDp: float32(scale), PxPerSp: float32(scale)}}
		line := ts.th.Measure(gtx, "", kit.Large).Y
		tk, ok := findLast(ts.w, "ETHUSDT") // the watchlist, under the dialog, has one too
		if !ok || tk.Min != row.Min.Add(image.Pt(px(20), px(8)+(px(24)-line)/2)) || tk.Dy() != line {
			t.Errorf("%d×: the ticker is at %v (found %v), the row at %v", scale, tk, ok, row)
		}
		name, ok := ts.w.Find("Ethereum / TetherUS")
		if !ok || name.Min != row.Min.Add(image.Pt(px(20), px(32))) || name.Dy() != px(18) {
			t.Errorf("%d×: the name is at %v (found %v)", scale, name, ok)
		}
		badge, ok := ts.w.Find("CRYPTO")
		if !ok || badge.Min.X != name.Max.X+px(searchBadgeGap+searchBadgePad) || badge.Dy() != ts.th.Measure(gtx, "", kit.Badge).Y {
			t.Errorf("%d×: the type is at %v (found %v), the name ends at %d", scale, badge, ok, name.Max.X)
		}
		exch, ok := ts.w.Find("Binance")
		if !ok || exch.Max.X != row.Max.X-px(20) || exch.Min.Y != row.Min.Y+px(20) {
			t.Errorf("%d×: the exchange is at %v (found %v)", scale, exch, ok)
		}
		if r, ok := ts.w.Find("ETHA"); !ok || r.Min.Y != tk.Min.Y+px(2*searchRowH) {
			t.Errorf("%d×: the third row's ticker is at %v", scale, r)
		}
	}
}

func TestKeysPick(t *testing.T) {
	ts := searchShell(t, image.Pt(1280, 800), 1, map[string][]Symbol{"ETH": ethResults})
	ts.openTyped(t, "eth")
	if ts.search.list.Selected != -1 {
		t.Errorf("a row is highlighted before a key: %d", ts.search.list.Selected)
	}
	// Up stops at the first row; each row's symbol goes into the field, without a search.
	for _, step := range []struct {
		key  key.Name
		want int
	}{{key.NameDownArrow, 0}, {key.NameUpArrow, 0}, {key.NameDownArrow, 1}, {key.NameDownArrow, 2}, {key.NameUpArrow, 1}} {
		ts.w.Press(step.key, 0)
		if got := ts.search.list.Selected; got != step.want {
			t.Fatalf("after %s row %d is highlighted, want %d", step.key, got, step.want)
		}
		if got := ts.search.field.Text(); got != ethResults[step.want].ID {
			t.Errorf("after %s the field has %q", step.key, got)
		}
	}
	ts.w.Advance(time.Second)
	if got := ts.searches(); len(got) != 2 { // the symbol button's and ETH
		t.Errorf("the keys searched: %q", got)
	}
	ts.w.Press(key.NameReturn, 0)
	if ts.searchOpen() {
		t.Error("the dialog is still open after Enter")
	}
	if got := ts.symbolOf(); got != "COINBASE:ETHUSD" {
		t.Errorf("Enter on the second row made the symbol %q", got)
	}
}

func TestEnterWithoutAHighlightOpensTheText(t *testing.T) {
	ts := searchShell(t, image.Pt(1280, 800), 1, map[string][]Symbol{"BITCO": {{ID: "BINANCE:BTCUSDT", Name: "Bitcoin", Type: "crypto", Exchange: "Binance"}}})
	ts.openTyped(t, "bitco")
	ts.w.Press(key.NameReturn, 0)
	if got := ts.symbolOf(); got != "BITCO" || ts.searchOpen() {
		t.Errorf("Enter with no row highlighted made the symbol %q; open: %v", got, ts.searchOpen())
	}
}

func TestRawSymbol(t *testing.T) {
	ts := searchShell(t, image.Pt(1280, 800), 1, nil)
	ts.openTyped(t, "vod.l")
	if _, ok := ts.w.Find("Open VOD.L"); !ok {
		t.Errorf("no row offers to open VOD.L: %v", ts.w.Texts())
	}
	if _, ok := ts.w.Find("press Enter"); !ok {
		t.Error("the row doesn't say press Enter")
	}
	ts.w.Press(key.NameReturn, 0)
	if got := ts.symbolOf(); got != "VOD.L" || ts.searchOpen() {
		t.Errorf("Enter made the symbol %q; open: %v", got, ts.searchOpen())
	}
	// A click on the row does the same.
	ts.openTyped(t, "^ftse")
	r := ts.rowAt(0, 1)
	ts.w.Click(centre(r))
	if got := ts.symbolOf(); got != "^FTSE" || ts.searchOpen() {
		t.Errorf("a click on the row made the symbol %q; open: %v", got, ts.searchOpen())
	}
}

func TestClickPicks(t *testing.T) {
	ts := searchShell(t, image.Pt(1280, 800), 1, map[string][]Symbol{"ETH": ethResults})
	ts.openTyped(t, "eth")
	ts.w.Click(centre(ts.rowAt(2, 1)))
	if ts.searchOpen() {
		t.Error("the dialog is still open after the click")
	}
	if got := ts.symbolOf(); got != "NASDAQ:ETHA" {
		t.Errorf("a click on the third row made the symbol %q", got)
	}
}

func TestEscAndAClickOutsideClose(t *testing.T) {
	ts := searchShell(t, image.Pt(1280, 800), 1, map[string][]Symbol{"ETH": ethResults})
	ts.openTyped(t, "eth")
	// Esc with the field typed in closes the dialog at once, as on tradingview.com.
	ts.w.Press(key.NameEscape, 0)
	if ts.searchOpen() {
		t.Fatal("Esc didn't close the dialog")
	}
	ts.w.Frame()
	if ts.typing() {
		t.Error("a field has the keyboard after Esc")
	}
	ts.openTyped(t, "eth")
	before := ts.chart.IndexAt(100)
	ts.w.Click(100, 600) // on the chart, outside the card
	if ts.searchOpen() {
		t.Error("a click outside the card didn't close it")
	}
	if ts.symbolOf() != "" || ts.chart.IndexAt(100) != before {
		t.Errorf("the click picked %q or reached the chart", ts.symbolOf())
	}
	ts.w.Press("L", key.ModAlt)
	if ts.chart.Mode() != scale.Log {
		t.Error("⌥L doesn't reach the chart after the dialog closed")
	}
}

func TestClear(t *testing.T) {
	ts := searchShell(t, image.Pt(1280, 800), 1, map[string][]Symbol{"ETH": ethResults})
	ts.openTyped(t, "eth")
	press(t, ts.w, "Clear")
	if got := ts.search.field.Text(); got != "" {
		t.Errorf("after Clear the field has %q", got)
	}
	if _, ok := ts.w.Find("Ethereum / TetherUS"); ok {
		t.Error("the results stay after Clear")
	}
	if _, ok := ts.w.FindButton("Clear"); ok {
		t.Error("Clear is there with an empty field")
	}
	ts.w.Type("e")
	if got := ts.search.field.Text(); got != "E" {
		t.Errorf("after Clear typing gives %q: the field lost the keyboard", got)
	}
}

func TestALetterOpensSearch(t *testing.T) {
	ts := searchShell(t, image.Pt(1280, 800), 1, map[string][]Symbol{"E": ethResults})
	ts.w.Press("E", 0)
	if !ts.searchOpen() {
		t.Fatal("E didn't open symbol search")
	}
	if got := ts.search.field.Text(); got != "E" {
		t.Errorf("the field has %q", got)
	}
	// At once, without the pause.
	for ts.search.runs.Pending() != "" {
		select {
		case <-ts.data.woke:
		case <-time.After(5 * time.Second):
			t.Fatal("the search for E didn't wake the window")
		}
	}
	ts.w.Frame()
	if got := ts.searches(); !slices.Equal(got, []string{"E"}) {
		t.Errorf("searched for %q", got)
	}
	if _, ok := ts.w.Find("Ethereum / TetherUS"); !ok {
		t.Error("the results for E aren't shown")
	}
	// The letter isn't selected: the next one goes after it.
	ts.w.Type("t")
	if got := ts.search.field.Text(); got != "ET" {
		t.Errorf("then t gives %q", got)
	}
}

func TestCaretOpensSearch(t *testing.T) {
	for _, tc := range []struct {
		goos string
		name key.Name
		web  bool
	}{
		{"darwin", "^", false},  // AppKit names the key with Shift held
		{"windows", "^", true},  // a browser's key is "^" on every system
		{"windows", "6", false}, // Windows names the key 6
	} {
		ts := searchShell(t, image.Pt(1280, 800), 1, nil)
		ts.cfg.GOOS, ts.cfg.Web, ts.keys.filters = tc.goos, tc.web, nil
		ts.w.Frame()
		ts.w.Press(tc.name, key.ModShift)
		if !ts.searchOpen() || ts.search.field.Text() != "^" {
			t.Errorf("%s, web %v: Shift+%s: open %v, the field has %q", tc.goos, tc.web, tc.name, ts.searchOpen(), ts.search.field.Text())
		}
	}
	// On a Mac Shift+6 doesn't come as 6, and 6 without Shift is a digit.
	ts := searchShell(t, image.Pt(1280, 800), 1, nil)
	ts.w.Press("6", 0)
	if ts.searchOpen() {
		t.Error("6 opened symbol search")
	}
}

// keystrokes is what a window gets for letters typed faster than it draws, in a system's order: on macOS
// AppKit's insertText comes before the key's press (Gio's keyDown), on Windows WM_KEYDOWN before WM_CHAR.
// The text of a key is small and its name a capital. A shifted key is named as each system names it: "!" is
// "!" with Shift on macOS (charactersIgnoringModifiers keeps Shift) and "1" with Shift on Windows (the
// virtual key). from is where the window's own editor state has its caret while no field has the keyboard.
func keystrokes(mac bool, from int, letters string) []event.Event {
	var evs []event.Event
	at := from
	for _, r := range letters {
		name, mods := key.Name(strings.ToUpper(string(r))), key.Modifiers(0)
		if r == '!' {
			mods = key.ModShift
			if !mac {
				name = "1"
			}
		}
		edit := []event.Event{
			key.EditEvent{Range: key.Range{Start: at, End: at}, Text: string(r)},
			key.SnippetEvent{Start: 0, End: at + 1},
			key.SelectionEvent{Start: at + 1, End: at + 1},
		}
		press := key.Event{Name: name, Modifiers: mods, State: key.Press}
		if mac {
			evs = append(evs, edit...)
			evs = append(evs, press)
		} else {
			evs = append(evs, press)
			evs = append(evs, edit...)
		}
		evs = append(evs, key.Event{Name: name, Modifiers: mods, State: key.Release})
		at++
	}
	return evs
}

// Review Focus 3: the first letter opens symbol search, and those typed before the field has the keyboard
// land in it, none lost or doubled, and none is taken as a shortcut: a digit among them doesn't open the
// change-interval box, and ⌥L among them doesn't switch the scale.
//
// Not covered: punctuation in the frame that opens the dialog. The shell reads letters, digits and "^"
// only, so "!" typed in that frame is lost on macOS (its text comes before any field has the keyboard),
// and on Windows Shift+1 goes in as "1". Here "!" comes after the field has the keyboard.
func TestTypingFastKeepsEveryLetter(t *testing.T) {
	tf := ""
	check := func(t *testing.T, what string, ts *testShell, want string) {
		t.Helper()
		if got := ts.search.field.Text(); got != want {
			t.Errorf("%s: the field has %q, want %q", what, got, want)
		}
		if tf == "" {
			tf = ts.shown.TF
		}
		if ts.host.IsOpen(&ts.box.popup) || ts.chart.Mode() != scale.Normal || ts.shown.TF != tf {
			t.Errorf("%s: a shortcut ran: interval box %v, scale %v, interval %s", what, ts.host.IsOpen(&ts.box.popup), ts.chart.Mode(), ts.shown.TF)
		}
	}
	// The brief's: the presses of E, T, H before any frame, then USDT typed into the field.
	ts := searchShell(t, image.Pt(1280, 800), 1, nil)
	ts.w.Send(key.Event{Name: "E", State: key.Press}, key.Event{Name: "T", State: key.Press}, key.Event{Name: "H", State: key.Press})
	check(t, "E, T, H", ts, "ETH")
	ts.w.Type("USDT")
	check(t, "then USDT", ts, "ETHUSDT")

	// ⌥L pressed with the burst is part of it, not a command.
	ts = searchShell(t, image.Pt(1280, 800), 1, nil)
	ts.w.Send(key.Event{Name: "E", State: key.Press}, key.Event{Name: "L", Modifiers: key.ModAlt, State: key.Press},
		key.Event{Name: "T", State: key.Press})
	check(t, "E, ⌥L, T", ts, "ET")

	// As macOS and Windows deliver them, with their text, and a digit among them.
	for _, mac := range []bool{true, false} {
		ts := searchShell(t, image.Pt(1280, 800), 1, nil)
		ts.w.Send(keystrokes(mac, 0, "es1")...)
		check(t, map[bool]string{true: "macOS", false: "Windows"}[mac], ts, "ES1")
		ts.w.Send(keystrokes(mac, 3, "!usdt")...)
		check(t, "then the rest", ts, "ES1!USDT")
	}

	// One letter in a frame of its own, then the rest before the next frame.
	ts = searchShell(t, image.Pt(1280, 800), 1, nil)
	ts.w.Send(keystrokes(true, 0, "b")...)
	ts.w.Send(keystrokes(true, 1, "tc")...)
	check(t, "b, then tc", ts, "BTC")
}

func TestPickIsCalled(t *testing.T) {
	ts := searchShell(t, image.Pt(1280, 800), 1, map[string][]Symbol{"ETH": ethResults})
	var mu sync.Mutex
	var got []string
	ts.openSearch("Add symbol", "", func(sym string) {
		mu.Lock()
		got = append(got, sym)
		mu.Unlock()
	}, nil)
	ts.w.Frame()
	if _, ok := ts.w.Find("Add symbol"); !ok {
		t.Error("the dialog isn't named Add symbol")
	}
	ts.w.Type("eth")
	ts.awaitSearch(t)
	ts.w.Click(centre(ts.rowAt(1, 1)))
	if !slices.Equal(got, []string{"COINBASE:ETHUSD"}) {
		t.Errorf("pick got %q", got)
	}
	if sym := ts.symbolOf(); sym != "" {
		t.Errorf("the state's symbol became %q", sym)
	}
}

func TestSearchSizes(t *testing.T) {
	for _, tc := range []struct {
		window, card image.Rectangle // in dp
	}{
		{image.Rect(0, 0, 1280, 800), image.Rect(220, 60, 1060, 740)},
		{image.Rect(0, 0, 600, 800), image.Rect(20, 119, 580, 681)},
		{image.Rect(0, 0, 900, 800), image.Rect(30, 60, 870, 740)},
		{image.Rect(0, 0, 1280, 600), image.Rect(220, 20, 1060, 580)},
		{image.Rect(0, 0, 801, 800), image.Rect(20, 60, 781, 740)},
	} {
		for _, scale := range []int{1, 2} {
			px := func(r image.Rectangle) image.Rectangle {
				return image.Rectangle{Min: r.Min.Mul(scale), Max: r.Max.Mul(scale)}
			}
			ts := searchShell(t, tc.window.Size().Mul(scale), float32(scale), map[string][]Symbol{"ETH": ethResults})
			ts.openTyped(t, "eth")
			card := ts.search.dialog.Rect()
			if card != px(tc.card) {
				t.Errorf("%d× in %v: the card is at %v, want %v", scale, tc.window.Size(), card, px(tc.card))
				continue
			}
			c := tc.card.Min
			// The field's text starts 52 dp inside the card (20 to the field, 32 to its text), Clear ends 20
			// inside it, 28 high in the middle of the field's 40.
			if r, ok := ts.w.FindButton("Clear"); !ok || r.Max.X != px(tc.card).Max.X-20*scale || r.Dy() != 28*scale || r.Min.Y != (c.Y+16+6)*scale {
				t.Errorf("%d×: Clear is at %v", scale, r)
			}
			if r := ts.rowAt(0, scale); r.Min.Y != (c.Y+69)*scale {
				t.Errorf("%d×: the first row is at %v", scale, r)
			}
		}
	}
	// The placeholder, where the field's text starts.
	ts := searchShell(t, image.Pt(1280, 800), 1, nil)
	ts.openSearch("Symbol search", "", nil, nil)
	ts.w.Frame()
	if r, ok := ts.w.Find(searchPlaceholder); !ok || r.Min.X != 272 {
		t.Errorf("the placeholder is at %v (found %v), want x 272", r, ok)
	}
}

// However the dialog closes, the search in flight is cancelled and nothing waits for its pause.
func TestClosingStopsTheSearch(t *testing.T) {
	for _, how := range []string{"click outside", "Esc", "pick"} {
		ts := searchShell(t, image.Pt(1280, 800), 1, map[string][]Symbol{"ETH": ethResults})
		ts.openTyped(t, "eth")
		cancelled := make(chan error, 1)
		ts.data.mu.Lock()
		ts.data.search = func(ctx context.Context, q string) ([]Symbol, error) {
			<-ctx.Done()
			cancelled <- ctx.Err()
			return nil, ctx.Err()
		}
		ts.data.mu.Unlock()
		ts.w.Type("u")
		ts.w.Advance(searchPause) // the search for ETHU starts, and blocks
		if ts.search.runs.Pending() != "ETHU" {
			t.Fatalf("%s: no search in flight: %q", how, ts.search.runs.Pending())
		}
		switch how {
		case "click outside":
			ts.w.Click(100, 600)
		case "Esc":
			ts.w.Press(key.NameEscape, 0)
		case "pick":
			ts.w.Click(centre(ts.rowAt(0, 1)))
		}
		if ts.searchOpen() {
			t.Fatalf("%s: the dialog is open", how)
		}
		select {
		case err := <-cancelled:
			if err == nil {
				t.Errorf("%s: the search ended without its context's error", how)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: the search in flight wasn't cancelled", how)
		}
		if ts.search.runs.Pending() != "" || !ts.search.due.IsZero() || ts.search.now {
			t.Errorf("%s: a search is left: pending %q, due %v, now %v", how, ts.search.runs.Pending(), ts.search.due, ts.search.now)
		}
	}
	// Typed and closed before the pause has passed: nothing is searched for.
	ts := searchShell(t, image.Pt(1280, 800), 1, nil)
	ts.openSearch("Symbol search", "", nil, nil)
	ts.w.Frame()
	ts.w.Type("x")
	ts.w.Click(100, 600)
	ts.w.Advance(time.Second)
	if got := ts.searches(); len(got) > 0 {
		t.Errorf("searched for %q after the dialog closed", got)
	}
}

// A row written into the field by an arrow isn't searched for, and neither is what was typed before it,
// whose pause hadn't passed: the highlight stays.
func TestAnArrowDropsTheSearchThatWaits(t *testing.T) {
	ts := searchShell(t, image.Pt(1280, 800), 1, map[string][]Symbol{"ETH": ethResults})
	ts.openTyped(t, "eth")
	before := ts.searches()
	ts.w.Type("x") // ETHX waits for the pause
	ts.w.Press(key.NameDownArrow, 0)
	ts.w.Advance(time.Second)
	if got := ts.searches(); !slices.Equal(got, before) {
		t.Errorf("searched for %q after the arrow", got[len(before):])
	}
	if ts.search.list.Selected != 0 || ts.search.field.Text() != "BINANCE:ETHUSDT" {
		t.Errorf("row %d is highlighted and the field has %q", ts.search.list.Selected, ts.search.field.Text())
	}
}

// A search that fails is logged, and the dialog offers the typed text as when nothing matches.
func TestAFailedSearchIsLogged(t *testing.T) {
	logged := quiet(t)
	ts := searchShell(t, image.Pt(1280, 800), 1, nil)
	ts.data.mu.Lock()
	ts.data.search = func(context.Context, string) ([]Symbol, error) { return nil, errors.New("no network") }
	ts.data.mu.Unlock()
	ts.openTyped(t, "eth")
	if !slices.ContainsFunc(*logged, func(l string) bool { return strings.Contains(l, `"ETH"`) && strings.Contains(l, "no network") }) {
		t.Errorf("the failure isn't logged: %q", *logged)
	}
	if _, ok := ts.w.Find("Open ETH"); !ok {
		t.Error("the dialog doesn't offer to open ETH")
	}
}
