package layouts

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"tradecraft/internal/state"
)

var at = time.UnixMilli(1765400000000)

const atMS = "1765400000000"

func parse(t *testing.T, text string) *state.State {
	t.Helper()
	st, err := state.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// text is the state as it is saved, without line breaks.
func text(t *testing.T, st *state.State) string {
	t.Helper()
	b, err := st.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := json.Compact(&out, b); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func is(t *testing.T, st *state.State, want string) {
	t.Helper()
	if same, err := state.SameJSON([]byte(text(t, st)), []byte(want)); err != nil || !same {
		t.Errorf("the state is\n%s; want\n%s (%v)", text(t, st), want, err)
	}
}

func ptr[T any](v T) *T { return &v }

func symbols(panes []state.Pane) (out []string) {
	for _, p := range panes {
		out = append(out, *p.Symbol)
	}
	return out
}

const two = `{"layout":"1","panes":[{"symbol":"A1"}],"active":0,"layoutId":"A","layouts":{` +
	`"A":{"name":"a","layout":"s","panes":[{"symbol":"A1"}],"active":0,"opened":5},` +
	`"B":{"name":"b","layout":"2h","panes":[{"symbol":"B1"},{"symbol":"B2"}],"active":1,"sync":{"symbol":true,"time":true},"splits":[2,1],"replay":{"at":7},"opened":9}}}`

func TestOpenOfAStateWithoutLayouts(t *testing.T) {
	const browser = `{"layout":"2v","panes":[{"symbol":"X"},{"symbol":"Y"}],"active":1,"settings":{"syncSymbol":true}}`
	st := parse(t, browser)
	o := OpenOf(st, "")
	if o.ID != "" || o.Name != Unnamed || o.Grid != "2h" || !slices.Equal(symbols(o.Panes), []string{"X", "Y"}) || o.Active != 1 ||
		o.Splits != nil || o.Replay != nil || !o.Autosave || o.Unsaved {
		t.Errorf("the browser's two columns open as %+v", o)
	}
	if g, known := Of(o.Grid); !known || !g.Root.Cols || g.Count != 2 {
		t.Errorf("the grid is %+v", g)
	}
	if o.Sync != (SyncFlags{Symbol: true, Crosshair: true}) {
		t.Errorf("the sync is %+v", o.Sync)
	}
	// Reading writes nothing, and what was read is a copy.
	*o.Panes[0].Symbol = "changed"
	is(t, st, browser)
	// The browser's 3 comes with its columns 2 : 1.
	if o := OpenOf(parse(t, `{"layout":"3","panes":[{"symbol":"X"}]}`), ""); o.Grid != "3s" || !slices.Equal(o.Splits, []float64{2, 1, 1, 1}) {
		t.Errorf("the browser's 3 opens as %+v", o)
	}
	// An empty state, an odd one and an id are one chart-less layout all the same.
	for _, odd := range []string{`{}`, `{"layout":5,"panes":null,"active":"x","settings":7}`, `{"layout":"12x","active":9,"panes":[{"symbol":"X"}],"layouts":{}}`, `{"layouts":{"A":7},"layoutId":"A","active":-1}`} {
		st := parse(t, odd)
		o := OpenOf(st, "A")
		if o.ID != "" || o.Name != Unnamed || o.Active != 0 || !o.Sync.Crosshair {
			t.Errorf("%s opens as %+v", odd, o)
		}
		if _, known := Of(o.Grid); o.Grid != "s" && known {
			t.Errorf("%s has the grid %s", odd, o.Grid)
		}
		is(t, st, odd)
	}
	if g, known := Of(OpenOf(parse(t, `{"layout":"12x"}`), "").Grid); known || g.Count != 12 {
		t.Errorf("a grid of twelve that nobody knows is shown as %+v", g)
	}
	if o := OpenOf(parse(t, `{"settings":{"autosave":false}}`), ""); o.Autosave {
		t.Error("autosave is on when the settings say off")
	}
}

func TestCrosshairSyncIsOnWhenAbsent(t *testing.T) {
	st := parse(t, `{"layoutId":"A","layouts":{"A":{"panes":[]},"B":{"sync":{"crosshair":false,"interval":true,"dateRange":true}},"C":{"sync":{}}}}`)
	if o := OpenOf(st, "A"); o.Sync != (SyncFlags{Crosshair: true}) {
		t.Errorf("a layout without sync has %+v", o.Sync)
	}
	if o := OpenOf(st, "C"); o.Sync != (SyncFlags{Crosshair: true}) {
		t.Errorf("a layout with an empty sync has %+v", o.Sync)
	}
	if o := OpenOf(st, "B"); o.Sync != (SyncFlags{Interval: true, DateRange: true}) {
		t.Errorf("B has %+v", o.Sync)
	}
	// A state without layouts keeps the browser's switch when it has one.
	if o := OpenOf(parse(t, `{"settings":{"syncCrosshair":false}}`), ""); o.Sync.Crosshair {
		t.Error("the browser's crosshair sync was off")
	}
	if o := OpenOf(parse(t, `{"settings":{"theme":"dark"}}`), ""); !o.Sync.Crosshair {
		t.Error("crosshair sync is off without a setting")
	}
}

func TestOpenOfAnotherLayoutIsItsEntry(t *testing.T) {
	st := parse(t, two)
	o := OpenOf(st, "B")
	if o.ID != "B" || o.Name != "b" || o.Grid != "2h" || !slices.Equal(symbols(o.Panes), []string{"B1", "B2"}) || o.Active != 1 ||
		!slices.Equal(o.Splits, []float64{2, 1}) || o.Replay == nil || *o.Replay.At != 7 || o.Unsaved ||
		o.Sync != (SyncFlags{Symbol: true, Crosshair: true, Time: true}) {
		t.Errorf("B opens as %+v", o)
	}
	if o := OpenOf(st, ""); o.ID != "A" || o.Name != "a" || o.Grid != "s" {
		t.Errorf("the open layout is %+v", o)
	}
	// What was read is a copy.
	o.Splits[0], *o.Replay.At, *o.Panes[0].Symbol = 9, 9, "changed"
	is(t, st, two)
}

func TestOpenOfReadsTheDraft(t *testing.T) {
	st := parse(t, `{"layoutId":"A","layouts":{"A":{"name":"a","layout":"s","panes":[{"symbol":"A1"}],"active":0,"sync":{"symbol":true},"replay":{"at":3},`+
		`"draft":{"layout":"2v","panes":[{"symbol":"D1"},{"symbol":"D2"}],"active":1,"splits":[1,3]}}}}`)
	o := OpenOf(st, "")
	if !o.Unsaved || o.Name != "a" || o.Grid != "2v" || !slices.Equal(symbols(o.Panes), []string{"D1", "D2"}) || o.Active != 1 ||
		!slices.Equal(o.Splits, []float64{1, 3}) || o.Sync != (SyncFlags{Crosshair: true}) || o.Replay == nil {
		t.Errorf("a layout with a draft opens as %+v", o)
	}
}

func TestALayoutIdThatNamesNothingOpensTheFirst(t *testing.T) {
	st := parse(t, two)
	*st.LayoutID = "gone"
	if o := OpenOf(st, ""); o.ID != "B" {
		t.Errorf("the layout opened last is B; got %+v", o)
	}
	if o := OpenOf(st, "nor this"); o.ID != "B" {
		t.Errorf("an id that names nothing opens %+v", o)
	}
	st.LayoutID = nil
	if o := OpenOf(st, ""); o.ID != "B" {
		t.Errorf("without a layoutId: %+v", o)
	}
	// Without a time on any, the one with the smallest id, wherever it is in the file. A layout that isn't
	// one is passed over.
	st = parse(t, `{"layoutId":7,"layouts":{"odd":3,"Y":{"name":"y"},"X":{"name":"x"}}}`)
	if o := OpenOf(st, ""); o.ID != "X" || o.Name != "x" || o.Grid != "s" || o.Panes != nil || o.Active != 0 {
		t.Errorf("got %+v", o)
	}
	before := text(t, st)
	// The first edit of such a state names the layout it shows as the open one.
	if id := Edit(st, "", at, func(l *state.Layout) { l.Grid = ptr("2h") }); id != "X" || *st.LayoutID != "X" {
		t.Errorf("the edit went to %q, and layoutId is %v", id, st.LayoutID)
	}
	if text(t, st) == before || !st.Layouts.Taken("odd") {
		t.Errorf("after the edit: %s", text(t, st))
	}
}

// A grid of four and six panes: all six are read, the shell shows four, and an edit keeps the six.
func TestPanesBeyondTheGridAreKept(t *testing.T) {
	st := parse(t, `{"layoutId":"A","layouts":{"A":{"layout":"4","active":5,"panes":[{"symbol":"1"},{"symbol":"2"},{"symbol":"3"},{"symbol":"4"},{"symbol":"5"},{"symbol":"6"}]}}}`)
	o := OpenOf(st, "")
	if g, _ := Of(o.Grid); len(o.Panes) != 6 || g.Count != 4 || o.Active != 5 {
		t.Errorf("opened as %+v", o)
	}
	Edit(st, "", at, func(l *state.Layout) { l.Panes[1].TF = ptr("1h") })
	if o := OpenOf(st, ""); !slices.Equal(symbols(o.Panes), []string{"1", "2", "3", "4", "5", "6"}) || *o.Panes[1].TF != "1h" {
		t.Errorf("after an edit: %+v", o)
	}
	// Fewer panes than the grid has, and an active chart that isn't there.
	st = parse(t, `{"layoutId":"A","layouts":{"A":{"layout":"4","active":3,"panes":[{"symbol":"1"}]}}}`)
	if o := OpenOf(st, ""); len(o.Panes) != 1 || o.Active != 0 {
		t.Errorf("opened as %+v", o)
	}
}

func TestTheFirstEditMigrates(t *testing.T) {
	const browser = `{"layout":"3","panes":[{"symbol":"X","indicators":[{"uid":"u","id":"ema"}]},{"symbol":"Y"},{"symbol":"Z"}],"active":2,` +
		`"watchlists":{"Main":["X"]},"settings":{"theme":"dark","syncCrosshair":false},"drawings":{"X":[{"id":"d"}]}}`
	st := parse(t, browser)
	id := Edit(st, "", at, func(l *state.Layout) { l.Active = ptr(0) })
	if len(id) != 8 || st.LayoutID == nil || *st.LayoutID != id || st.Layouts.Len() != 1 {
		t.Fatalf("the edit wrote %q: %s", id, text(t, st))
	}
	// One entry without a name, with the top-level charts, the edit, and the browser's sync. Nothing else
	// of the state is another, and the mirror is the store's to derive.
	is(t, st, `{"layout":"3","panes":[{"symbol":"X","indicators":[{"uid":"u","id":"ema"}]},{"symbol":"Y"},{"symbol":"Z"}],"active":2,`+
		`"watchlists":{"Main":["X"]},"settings":{"theme":"dark","syncCrosshair":false},"drawings":{"X":[{"id":"d"}]},"layoutId":"`+id+`","layouts":{"`+id+`":{`+
		`"layout":"3s","panes":[{"symbol":"X","indicators":[{"uid":"u","id":"ema"}]},{"symbol":"Y"},{"symbol":"Z"}],"active":0,`+
		`"sync":{"crosshair":false},"splits":[2,1,1,1],"updated":`+atMS+`,"opened":`+atMS+`}}}`)
	o := OpenOf(st, "")
	if o.ID != id || o.Name != Unnamed || o.Grid != "3s" || o.Sync.Crosshair || o.Sync.Symbol {
		t.Errorf("the migrated layout opens as %+v", o)
	}
	state.DeriveMirror(st)
	if *st.Layout != "3" || *st.Active != 0 || len(st.Panes) != 3 || *st.Settings.SyncCrosshair || *st.Settings.Theme != "dark" {
		t.Errorf("the mirror of the migrated layout is %s", text(t, st))
	}
	// The layout doesn't share its panes with the top level.
	st = parse(t, browser)
	id = Ensure(st, at)
	*st.Panes[0].Symbol = "changed"
	if l, _ := st.Layouts.Get(id); *l.Panes[0].Symbol != "X" {
		t.Error("the migrated layout shares its panes with the top-level ones")
	}
	// Ensure again makes no second one.
	if again := Ensure(st, at.Add(time.Hour)); again != id || st.Layouts.Len() != 1 {
		t.Errorf("a second Ensure gave %q", again)
	}
	// An empty state gets an empty layout, and no key it didn't have but the two.
	st = parse(t, `{}`)
	id = Ensure(st, at)
	is(t, st, `{"layoutId":"`+id+`","layouts":{"`+id+`":{"updated":`+atMS+`,"opened":`+atMS+`}}}`)
}

func TestEditWithAutosaveWritesTheEntry(t *testing.T) {
	st := parse(t, two)
	if id := Edit(st, "B", at, func(l *state.Layout) { l.Panes[0].Symbol = ptr("N"); l.Grid = ptr("2v") }); id != "B" {
		t.Errorf("the edit went to %q", id)
	}
	b, _ := st.Layouts.Get("B")
	if b.Draft != nil || *b.Panes[0].Symbol != "N" || *b.Grid != "2v" || *b.Updated != float64(at.UnixMilli()) || *b.Name != "b" || *b.Opened != 9 {
		t.Errorf("B is %+v", b)
	}
	// A draft from when autosave was off is saved into the entry by the first edit.
	st = parse(t, `{"layoutId":"A","layouts":{"A":{"name":"a","panes":[{"symbol":"saved"}],"draft":{"panes":[{"symbol":"working"},{"symbol":"second"}],"active":1}}}}`)
	Edit(st, "", at, func(l *state.Layout) { l.Panes[0].TF = ptr("1h") })
	is(t, st, `{"layoutId":"A","layouts":{"A":{"name":"a","panes":[{"symbol":"working","tf":"1h"},{"symbol":"second"}],"active":1,"updated":`+atMS+`}}}`)
	// An id that names no layout changes nothing.
	before := text(t, st)
	if id := Edit(st, "gone", at, func(*state.Layout) { t.Error("the edit of no layout ran") }); id != "" || text(t, st) != before {
		t.Errorf("an edit of no layout gave %q: %s", id, text(t, st))
	}
}

func TestEditWithoutAutosaveWritesTheDraft(t *testing.T) {
	st := parse(t, two)
	st.Settings = &state.Settings{Autosave: ptr(false)}
	a, _ := st.Layouts.Get("A")
	saved := state.CloneLayout(a)
	Edit(st, "A", at, func(l *state.Layout) {
		if l.Name != nil || l.Opened != nil {
			t.Errorf("the edit got more than a working copy: %+v", l)
		}
		l.Panes = append(l.Panes, state.Pane{Symbol: ptr("A2")})
		l.Grid = ptr("2h")
	})
	a, _ = st.Layouts.Get("A")
	if a.Draft == nil || *a.Grid != *saved.Grid || len(a.Panes) != 1 || a.Updated != nil {
		t.Errorf("the entry changed: %+v", a)
	}
	o := OpenOf(st, "A")
	if !o.Unsaved || o.Autosave || o.Grid != "2h" || !slices.Equal(symbols(o.Panes), []string{"A1", "A2"}) || o.Name != "a" {
		t.Errorf("opened as %+v", o)
	}
	// A second edit goes on in the same draft.
	Edit(st, "A", at, func(l *state.Layout) { l.Active = ptr(1) })
	if o := OpenOf(st, "A"); o.Active != 1 || len(o.Panes) != 2 {
		t.Errorf("opened as %+v", o)
	}
}

func TestEachLayoutKeepsItsOwnDraft(t *testing.T) {
	st := parse(t, two)
	st.Settings = &state.Settings{Autosave: ptr(false)}
	Edit(st, "A", at, func(l *state.Layout) { l.Panes[0].Symbol = ptr("A-draft") })
	Edit(st, "B", at, func(l *state.Layout) { l.Panes[0].Symbol = ptr("B-draft") })
	a, b := OpenOf(st, "A"), OpenOf(st, "B")
	if !a.Unsaved || !b.Unsaved || *a.Panes[0].Symbol != "A-draft" || *b.Panes[0].Symbol != "B-draft" || *b.Panes[1].Symbol != "B2" {
		t.Errorf("A is %+v and B is %+v", a, b)
	}
	Save(st, "A", at)
	if a, b := OpenOf(st, "A"), OpenOf(st, "B"); a.Unsaved || !b.Unsaved || *a.Panes[0].Symbol != "A-draft" {
		t.Errorf("after A was saved, A is %+v and B is %+v", a, b)
	}
}

func TestSaveAndDiscard(t *testing.T) {
	st := parse(t, two)
	st.Settings = &state.Settings{Autosave: ptr(false)}
	Edit(st, "B", at, func(l *state.Layout) { l.Panes = l.Panes[:1]; l.Splits = nil; l.Sync.Symbol = ptr(false) })
	Discard(st, "B")
	st.Settings = nil
	is(t, st, two)
	Discard(st, "B") // without a draft nothing happens
	Save(st, "B", at)
	Save(st, "gone", at)
	Discard(st, "gone")
	is(t, st, two)

	st.Settings = &state.Settings{Autosave: ptr(false)}
	Edit(st, "B", at, func(l *state.Layout) { l.Panes = l.Panes[:1]; l.Splits = nil; l.Sync.Symbol = ptr(false) })
	Save(st, "B", at.Add(time.Second))
	b, _ := st.Layouts.Get("B")
	if b.Draft != nil || len(b.Panes) != 1 || b.Splits != nil || *b.Sync.Symbol || !*b.Sync.Time || *b.Updated != float64(at.Add(time.Second).UnixMilli()) ||
		*b.Name != "b" || *b.Replay.At != 7 || *b.Opened != 9 {
		t.Errorf("after Save B is %+v", b)
	}
}

func TestSetOpenOnlyMovesLayoutId(t *testing.T) {
	st := parse(t, two)
	SetOpen(st, "B", at)
	is(t, st, `{"layout":"1","panes":[{"symbol":"A1"}],"active":0,"layoutId":"B","layouts":{`+
		`"A":{"name":"a","layout":"s","panes":[{"symbol":"A1"}],"active":0,"opened":5},`+
		`"B":{"name":"b","layout":"2h","panes":[{"symbol":"B1"},{"symbol":"B2"}],"active":1,"sync":{"symbol":true,"time":true},"splits":[2,1],"replay":{"at":7},"opened":`+atMS+`}}}`)
	SetOpen(st, "gone", at)
	if *st.LayoutID != "B" {
		t.Error("a layout that isn't there was opened")
	}
}

func TestEditOfANotOpenLayoutLeavesLayoutId(t *testing.T) {
	st := parse(t, two)
	Edit(st, "B", at, func(l *state.Layout) { l.Active = ptr(0) })
	a, _ := st.Layouts.Get("A")
	if *st.LayoutID != "A" || a.Updated != nil || *a.Opened != 5 {
		t.Errorf("after an edit of B: %s", text(t, st))
	}
	if b, _ := st.Layouts.Get("B"); *b.Opened != 9 || *b.Active != 0 {
		t.Errorf("B is %+v", b)
	}
}

func TestNewIDAvoidsTakenIds(t *testing.T) {
	var refused []string
	id := NewID(func(id string) bool {
		if len(refused) < 3 {
			refused = append(refused, id)
			return true
		}
		return false
	})
	if len(refused) != 3 || slices.Contains(refused, id) {
		t.Errorf("after %q were taken the id is %q", refused, id)
	}
	seen := map[string]bool{}
	for range 200 {
		id := NewID(nil)
		if len(id) != 8 || seen[id] {
			t.Fatalf("the id %q", id)
		}
		for _, c := range id {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
				t.Fatalf("the id %q has more than letters and digits", id)
			}
		}
		seen[id] = true
	}
	// Bytes that would favour some characters are drawn again.
	old := read
	defer func() { read = old }()
	n := byte(0)
	read = func(b []byte) (int, error) {
		for i := range b {
			b[i] = 255 - n // 255 down to 248 are passed over
			n++
		}
		return len(b), nil
	}
	if id := NewID(nil); id != "98765432" {
		t.Errorf("from the bytes 255, 254, … the id is %q", id)
	}
}

func TestNewPaneTakesActivesSymbolAndIntervalAndFirstsIndicators(t *testing.T) {
	st := parse(t, `{"panes":[`+
		`{"symbol":"FIRST","tf":"1D","type":"line","log":true,"scale":"percent","inverted":true,"compare":["C"],"compareOpts":{"C":{"scale":"pane"}},`+
		`"heights":{"":1,"u1":0.3},"look":{"grid":"none"},"syncGroup":"a","drawings":[{"id":"d"}],"x-newer":1,`+
		`"indicators":[{"uid":"u1","id":"rsi","params":{"length":14}},{"uid":"s1","id":"strategy:cross","params":{"fast":9}}]},`+
		`{"symbol":"ACTIVE","tf":"15m","type":"candles","indicators":[{"uid":"x","id":"ema"}],"look":{"grid":"both"}}]}`)
	first, active := st.Panes[0], st.Panes[1]
	p := NewPane(first, active)
	one := &state.State{Panes: []state.Pane{p}}
	is(t, one, `{"panes":[{"symbol":"ACTIVE","tf":"15m","indicators":[{"uid":"u1","id":"rsi","params":{"length":14}},{"uid":"s1","id":"strategy:cross","params":{"fast":9}}]}]}`)
	// The copy is its own.
	*p.Symbol, *p.TF, *p.Indicators[0].ID = "changed", "changed", "changed"
	p.Indicators[1].Params[1] = '!'
	if *first.Indicators[0].ID != "rsi" || string(first.Indicators[1].Params) != `{"fast":9}` || *active.Symbol != "ACTIVE" || *active.TF != "15m" {
		t.Error("the new pane shares its values with the ones it was made from")
	}
	// A layout without panes yet.
	if p := NewPane(state.Pane{}, state.Pane{}); p.Symbol != nil || p.TF != nil || p.Indicators != nil {
		t.Errorf("a pane from nothing is %+v", p)
	}
}

func TestAnEditThatChangesNothingWritesNothing(t *testing.T) {
	for _, autosave := range []bool{true, false} {
		st := parse(t, two)
		st.Settings = &state.Settings{Autosave: ptr(autosave)}
		before := text(t, st)
		if id := Edit(st, "B", at, func(l *state.Layout) { l.Panes[0].Symbol = ptr("B1") }); id != "B" {
			t.Errorf("autosave %v: the edit returned %q", autosave, id)
		}
		if text(t, st) != before {
			t.Errorf("autosave %v: an edit that changed nothing wrote\n%s", autosave, text(t, st))
		}
	}
}
