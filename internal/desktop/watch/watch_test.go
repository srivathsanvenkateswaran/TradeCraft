package watch

import (
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/state"
)

// lists builds an Ordered from name, symbols, name, symbols, ... in that order.
func lists(t *testing.T, kv ...any) *state.Ordered[[]string] {
	t.Helper()
	l := state.NewOrdered[[]string]()
	for i := 0; i < len(kv); i += 2 {
		l.Set(kv[i].(string), kv[i+1].([]string))
	}
	return l
}

func want(t *testing.T, l *state.Ordered[[]string], kv ...any) {
	t.Helper()
	var names []string
	for i := 0; i < len(kv); i += 2 {
		names = append(names, kv[i].(string))
	}
	if got := l.Keys(); !slices.Equal(got, names) {
		t.Fatalf("lists %q, want %q", got, names)
	}
	for i := 0; i < len(kv); i += 2 {
		got, _ := l.Get(kv[i].(string))
		if w := kv[i+1].([]string); !slices.Equal(got, w) {
			t.Errorf("%s is %q, want %q", kv[i], got, w)
		}
	}
}

func parse(t *testing.T, in string) *state.State {
	t.Helper()
	s, err := state.Parse([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// compact is the state's JSON without the indent, for comparing with a literal.
func compact(t *testing.T, s *state.State) string {
	t.Helper()
	b, err := s.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(strings.Fields(string(b)), "")
}

// fresh is quant-terminal/test/watchlist.test.js's fixture.
func fresh(t *testing.T) *state.Ordered[[]string] {
	return lists(t, "Main", []string{"A", "B", "C", "D"}, "Crypto", []string{"X", "Y"})
}

// The cases of quant-terminal/test/watchlist.test.js, one test each.

func TestMoveReordersWithinAList(t *testing.T) {
	l := fresh(t)
	if !Move(l, "Main", "D", "Main", "A") {
		t.Fatal("Move D before A: false")
	}
	want(t, l, "Main", []string{"D", "A", "B", "C"}, "Crypto", []string{"X", "Y"})
	Move(l, "Main", "D", "Main", "") // dropped at the end
	want(t, l, "Main", []string{"A", "B", "C", "D"}, "Crypto", []string{"X", "Y"})
	Move(l, "Main", "A", "Main", "C")
	want(t, l, "Main", []string{"B", "A", "C", "D"}, "Crypto", []string{"X", "Y"})
}

func TestMoveToAnotherListDoesntDuplicate(t *testing.T) {
	l := fresh(t)
	Move(l, "Main", "B", "Crypto", "Y")
	want(t, l, "Main", []string{"A", "C", "D"}, "Crypto", []string{"X", "B", "Y"})
	d := lists(t, "Main", []string{"A", "B"}, "Other", []string{"B", "Z"})
	Move(d, "Main", "B", "Other", "")
	want(t, d, "Main", []string{"A"}, "Other", []string{"Z", "B"})
}

func TestMoveOntoItselfOrAnUnknownListChangesNothing(t *testing.T) {
	l := fresh(t)
	if Move(l, "Main", "B", "Main", "B") {
		t.Error("a move onto itself: true")
	}
	if Move(l, "Main", "B", "Nope", "") {
		t.Error("a move to an unknown list: true")
	}
	if Move(l, "Nope", "B", "Main", "") {
		t.Error("a move from an unknown list: true")
	}
	want(t, l, "Main", []string{"A", "B", "C", "D"}, "Crypto", []string{"X", "Y"})
}

func TestShown(t *testing.T) {
	l := fresh(t)
	for _, c := range []struct {
		active  string
		showAll bool
		want    []string
	}{
		{"Crypto", true, []string{"Main", "Crypto"}},
		{"Crypto", false, []string{"Crypto"}},
		{"Gone", false, []string{"Main"}},
	} {
		if got := Shown(l, c.active, c.showAll); !slices.Equal(got, c.want) {
			t.Errorf("Shown(%q, %v) = %q, want %q", c.active, c.showAll, got, c.want)
		}
	}
	if got := Shown(state.NewOrdered[[]string](), "Main", false); len(got) != 0 {
		t.Errorf("Shown with no lists = %q", got)
	}
}

func TestDefault(t *testing.T) {
	d := Default()
	want(t, d, "Main", []string{"BINANCE:BTCUSDT", "BINANCE:ETHUSDT", "BINANCE:SOLUSDT", "US:AAPL", "US:NVDA", "US:SPY", "US:QQQ", "FX:EURUSD"})
	Add(d, "Main", "US:MSFT")
	if m, _ := Default().Get("Main"); len(m) != 8 {
		t.Errorf("a change to one default reached the next: %q", m)
	}
}

func TestListsDefaultIsNotWritten(t *testing.T) {
	s := parse(t, `{"layout":"1"}`)
	l := Lists(s)
	if m, ok := l.Get("Main"); !ok || len(m) != 8 || l.Len() != 1 {
		t.Fatalf("Lists of a state without lists: %q", l.Keys())
	}
	Add(l, "Main", "US:MSFT")
	if s.Watchlists != nil {
		t.Errorf("the state got lists: %q", s.Watchlists.Keys())
	}
	if got := compact(t, s); got != `{"layout":"1"}` {
		t.Errorf("the state is written as %s", got)
	}
}

func TestListsIsACopy(t *testing.T) {
	s := parse(t, `{"watchlists":{"Main":["A","B"],"Swing":[]}}`)
	l := Lists(s)
	want(t, l, "Main", []string{"A", "B"}, "Swing", []string{})
	Move(l, "Main", "B", "Main", "A")
	Add(l, "Swing", "C")
	NewList(l, "New")
	if got := compact(t, s); got != `{"watchlists":{"Main":["A","B"],"Swing":[]}}` {
		t.Errorf("a change to Lists reached the state: %s", got)
	}
}

func TestActive(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`{}`, "Main"},
		{`{"activeWatchlist":"Main"}`, "Main"},
		{`{"watchlists":{"Main":[],"Swing":[]},"activeWatchlist":"Swing"}`, "Swing"},
		// A name that isn't a list, which two browser tabs can leave behind: the first list, as app.js's
		// activeList has it.
		{`{"watchlists":{"Main":[],"Swing":[]},"activeWatchlist":"Gone"}`, "Main"},
		{`{"watchlists":{"Swing":[]}}`, "Swing"},
		// No list at all: addSymbol's name for the one it makes.
		{`{"watchlists":{},"activeWatchlist":"Tech"}`, "Tech"},
		{`{"watchlists":{}}`, "Main"},
		{`{"watchlists":{},"activeWatchlist":""}`, "Main"},
	} {
		if got := Active(parse(t, c.in)); got != c.want {
			t.Errorf("Active(%s) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestAddRemove(t *testing.T) {
	l := lists(t, "Main", []string{"A"}, "Other", []string{})
	if !Add(l, "Other", "B") {
		t.Error("Add B: false")
	}
	if Add(l, "Other", "B") {
		t.Error("Add B again: true")
	}
	Add(l, "Main", "C")
	if Add(l, "Gone", "D") {
		t.Error("Add to a list that isn't there: true")
	}
	want(t, l, "Main", []string{"A", "C"}, "Other", []string{"B"})
	Remove(l, "Main", "A")
	Remove(l, "Main", "Q")
	Remove(l, "Gone", "B")
	want(t, l, "Main", []string{"C"}, "Other", []string{"B"})

	// Without any list Add makes one, as addSymbol does.
	none := state.NewOrdered[[]string]()
	if !Add(none, "Tech", "B") {
		t.Error("Add to no lists: false")
	}
	want(t, none, "Tech", []string{"B"})
}

func TestNewList(t *testing.T) {
	l := fresh(t)
	if NewList(l, "") {
		t.Error(`NewList(""): true`)
	}
	if NewList(l, "Crypto") {
		t.Error("NewList of an existing name: true")
	}
	if !NewList(l, "Tech") {
		t.Error("NewList(Tech): false")
	}
	want(t, l, "Main", []string{"A", "B", "C", "D"}, "Crypto", []string{"X", "Y"}, "Tech", []string{})
	if got := compact(t, &state.State{Watchlists: l}); !strings.HasSuffix(got, `"Tech":[]}}`) {
		t.Errorf("a new list is written as %s, want an empty array", got)
	}
}

func TestRenameList(t *testing.T) {
	l := lists(t, "Main", []string{"A"}, "Crypto", []string{"X", "Y"}, "Tech", []string{"T"})
	if !RenameList(l, "Crypto", "Coins") {
		t.Fatal("RenameList(Crypto, Coins): false")
	}
	want(t, l, "Main", []string{"A"}, "Coins", []string{"X", "Y"}, "Tech", []string{"T"})
	for _, c := range [][2]string{{"Coins", "Tech"}, {"Coins", ""}, {"Gone", "New"}, {"Coins", "Coins"}} {
		if RenameList(l, c[0], c[1]) {
			t.Errorf("RenameList(%q, %q): true", c[0], c[1])
		}
	}
	want(t, l, "Main", []string{"A"}, "Coins", []string{"X", "Y"}, "Tech", []string{"T"})
}

func TestDeleteList(t *testing.T) {
	one := lists(t, "Main", []string{"A"})
	if _, ok := DeleteList(one, "Main"); ok {
		t.Error("deleted the only list")
	}
	want(t, one, "Main", []string{"A"})

	two := lists(t, "Main", []string{"A"}, "Swing", []string{"B"})
	if _, ok := DeleteList(two, "Gone"); ok {
		t.Error("deleted a list that isn't there")
	}
	next, ok := DeleteList(two, "Main")
	if !ok || next != "Swing" {
		t.Errorf("DeleteList(Main) = %q, %v; want Swing, true", next, ok)
	}
	want(t, two, "Swing", []string{"B"})

	three := lists(t, "Main", []string{}, "Swing", []string{}, "Tech", []string{})
	if next, _ := DeleteList(three, "Swing"); next != "Main" {
		t.Errorf("next after deleting the middle list: %q, want Main", next)
	}
}

// A value in the lists that isn't a list of names (written by hand, or by a newer version) stays in its
// place through every operation, and the lists keep their order, so the browser reads back what it
// wrote with the desktop's change and nothing else.
func TestOddMembersAndOrderSurvive(t *testing.T) {
	s := parse(t, `{"watchlists":{"Main":["A","B"],"Odd":{"x":1},"Swing":["C"],"Tail":5},"activeWatchlist":"Swing","other":true}`)
	l := Lists(s)
	Move(l, "Main", "B", "Swing", "C")
	Add(l, "Main", "D")
	Remove(l, "Swing", "C")
	RenameList(l, "Swing", "Trades")
	NewList(l, "New")
	DeleteList(l, "Main")
	NewList(l, "Main")
	s.Watchlists = l
	got := compact(t, s)
	w := `{"watchlists":{"Odd":{"x":1},"Trades":["B"],"Tail":5,"New":[],"Main":[]},"activeWatchlist":"Swing","other":true}`
	if got != w {
		t.Errorf("written as\n%s\nwant\n%s", got, w)
	}
	if again := compact(t, parse(t, got)); again != got {
		t.Errorf("read back as %s", again)
	}
}

// The operations make new slices: a list that a caller holds from before doesn't change under it.
func TestOperationsDontShareSlices(t *testing.T) {
	main := []string{"A", "B", "C"}
	l := lists(t, "Main", main, "Other", []string{})
	Move(l, "Main", "C", "Main", "A")
	Remove(l, "Main", "B")
	Add(l, "Main", "D")
	if !slices.Equal(main, []string{"A", "B", "C"}) {
		t.Errorf("the caller's slice became %q", main)
	}
}

func TestExchange(t *testing.T) {
	for in, w := range map[string]string{
		"BINANCE:BTCUSDT": "BINANCE",
		"US:AAPL":         "US",
		"SPREAD:BINANCE:BTCUSDT / BINANCE:ETHUSDT": "SPREAD",
		"AAPL": "AAPL", // api.js: split(":")[0] is the whole id
		"":     "",
	} {
		if got := Exchange(in); got != w {
			t.Errorf("Exchange(%q) = %q, want %q", in, got, w)
		}
	}
}

// Order is JavaScript's order of an object's keys: whole numbers first, by size, then the rest as they are.
func TestOrder(t *testing.T) {
	for _, tc := range []struct{ in, want []string }{
		{[]string{"Main", "Swing"}, []string{"Main", "Swing"}},
		{[]string{"Main", "2024", "7", "007", "0", "-1", "1.5", "4294967294", "4294967295", "99999999999"},
			[]string{"0", "7", "2024", "4294967294", "Main", "007", "-1", "1.5", "4294967295", "99999999999"}},
		{nil, []string{}},
	} {
		in := slices.Clone(tc.in)
		if got := Order(tc.in); !slices.Equal(got, tc.want) {
			t.Errorf("Order(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if !slices.Equal(tc.in, in) {
			t.Errorf("Order changed its argument to %q", tc.in)
		}
	}
}
