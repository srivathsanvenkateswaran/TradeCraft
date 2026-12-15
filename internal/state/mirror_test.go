package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// twoLayouts is a state with the layouts A, one chart, and B, two columns with symbol sync on and crosshair
// sync off. A is open, and the mirror is A's.
const twoLayouts = `{"layout":"1","panes":[{"symbol":"A1"}],"active":0,"watchlists":{"Main":["X"]},` +
	`"settings":{"theme":"dark","syncCrosshair":true,"syncSymbol":false},"layoutId":"A","layouts":{` +
	`"A":{"name":"a","layout":"s","panes":[{"symbol":"A1"}],"active":0},` +
	`"B":{"name":"b","layout":"2h","panes":[{"symbol":"B1"},{"symbol":"B2"}],"active":1,"sync":{"symbol":true,"crosshair":false}}}}`

// layoutsStore is a store on twoLayouts, whose writes of a layout have the time 1000.
func layoutsStore(t *testing.T) (*Store, string) {
	t.Helper()
	delay(t, time.Hour)
	old := NowMS
	NowMS = func() float64 { return 1000 }
	t.Cleanup(func() { NowMS = old })
	dir := t.TempDir()
	write(t, dir, twoLayouts)
	return open(t, dir), dir
}

// layoutText is the JSON of one layout of the store, or "" when it has none with that id.
func layoutText(t *testing.T, st *Store, id string) string {
	t.Helper()
	var all map[string]json.RawMessage
	if err := json.Unmarshal(st.Get("layouts"), &all); err != nil {
		t.Fatal(err)
	}
	return string(all[id])
}

func patchFrom(t *testing.T, st *Store, layout, body string) error {
	t.Helper()
	var p patch
	if err := json.Unmarshal([]byte(body), &p); err != nil {
		t.Fatal(err)
	}
	return st.PatchFrom("http:browser", layout, p)
}

func isJSON(t *testing.T, what string, got []byte, want string) {
	t.Helper()
	if same, err := SameJSON(got, []byte(want)); err != nil || !same {
		t.Errorf("%s is %s; want %s (%v)", what, got, want, err)
	}
}

func TestPartsSplitsLayoutsById(t *testing.T) {
	s := parse(t, `{"layout":"1","layoutId":"A","layouts":{"A":{"name":"a"},"B":7,"C":{"panes":[]}},"drawings":{"S":[]}}`)
	keys, keyed, err := s.Parts()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := keys["layouts"]; ok {
		t.Error("the layouts are a top-level part as well")
	}
	if string(keys["layoutId"]) != `"A"` || string(keys["layout"]) != `"1"` {
		t.Errorf("the keys are %s", keys)
	}
	want := map[string]string{"A": `{"name":"a"}`, "B": `7`, "C": `{"panes":[]}`}
	if len(keyed["layouts"]) != len(want) {
		t.Errorf("the layouts are %s", keyed["layouts"])
	}
	for id, text := range want {
		if string(keyed["layouts"][id]) != text {
			t.Errorf("layout %s is %s", id, keyed["layouts"][id])
		}
	}
	if string(keyed["drawings"]["S"]) != `[]` {
		t.Errorf("the drawings are %s", keyed["drawings"])
	}
	// Layouts that aren't an object are in neither, as drawings that aren't.
	keys, keyed, err = parse(t, `{"layouts":null}`).Parts()
	if err != nil || len(keys) != 0 || len(keyed["layouts"]) != 0 {
		t.Errorf("%v %v %v", keys, keyed, err)
	}

	// Settle forgets a layout's value that didn't fit once an edit has put a fitting one in its place.
	s = parse(t, `{"layouts":{"A":{"panes":"none"},"B":7}}`)
	a, _ := s.Layouts.Get("A")
	a.Panes = []Pane{{Symbol: ptr("X")}}
	s.Layouts.Set("A", a)
	s.Layouts.Set("B", Layout{Name: ptr("b")})
	if _, keyed, err = s.Settle(); err != nil {
		t.Fatal(err)
	}
	if string(keyed["layouts"]["A"]) != `{"panes":[{"symbol":"X"}]}` || string(keyed["layouts"]["B"]) != `{"name":"b"}` {
		t.Errorf("the layouts are %s", keyed["layouts"])
	}
	a, _ = s.Layouts.Get("A")
	a.Panes = nil
	s.Layouts.Set("A", a)
	s.Layouts.Delete("B")
	if got := marshalCompact(t, s); string(got) != `{"layouts":{"A":{}}}` {
		t.Errorf("the odd values are back: %s", got)
	}
}

func TestMergeLayoutsById(t *testing.T) {
	s := parse(t, `{"layouts":{"A":{"name":"a","x":1},"B":{"name":"b"},"C":{"name":"c"}}}`)
	if err := s.Merge(patch{"layouts": json.RawMessage(`{"A":{"name":"new"},"C":null,"D":{"name":"d"}}`)}); err != nil {
		t.Fatal(err)
	}
	if got := marshalCompact(t, s); string(got) != `{"layouts":{"A":{"name":"new"},"B":{"name":"b"},"D":{"name":"d"}}}` {
		t.Errorf("merged into %s", got)
	}
	if err := s.Merge(patch{"layouts": json.RawMessage(`{"A":null}`)}); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Layouts.Get("A"); ok || s.Layouts.Len() != 2 {
		t.Errorf("a null layout isn't removed: %s", marshalCompact(t, s))
	}
	// Into a state without layouts.
	s = parse(t, `{}`)
	if err := s.Merge(patch{"layouts": json.RawMessage(`{"A":{"name":"a"}}`)}); err != nil {
		t.Fatal(err)
	}
	if got := marshalCompact(t, s); string(got) != `{"layouts":{"A":{"name":"a"}}}` {
		t.Errorf("merged into %s", got)
	}
}

func TestDeriveMirrorFromTheWorkingCopy(t *testing.T) {
	s := parse(t, twoLayouts)
	*s.LayoutID = "B"
	DeriveMirror(s)
	if *s.Layout != "2v" || len(s.Panes) != 2 || *s.Panes[1].Symbol != "B2" || *s.Active != 1 ||
		!*s.Settings.SyncSymbol || *s.Settings.SyncCrosshair || *s.Settings.Theme != "dark" {
		t.Errorf("the mirror of B is %s", marshalCompact(t, s))
	}
	// With a draft, the draft's charts.
	b, _ := s.Layouts.Get("B")
	b.Draft = &Layout{Grid: ptr("s"), Panes: []Pane{{Symbol: ptr("D1")}}}
	s.Layouts.Set("B", b)
	DeriveMirror(s)
	if *s.Layout != "1" || len(s.Panes) != 1 || *s.Panes[0].Symbol != "D1" || s.Active != nil ||
		*s.Settings.SyncSymbol || !*s.Settings.SyncCrosshair {
		t.Errorf("the mirror of B's draft is %s", marshalCompact(t, s))
	}
	// The mirror is a copy.
	*s.Panes[0].Symbol = "changed"
	if b, _ = s.Layouts.Get("B"); *b.Draft.Panes[0].Symbol != "D1" {
		t.Error("the mirror shares its panes with the layout")
	}
	// Deriving again changes nothing.
	DeriveMirror(s)
	before := marshal(t, s)
	DeriveMirror(s)
	if got := marshal(t, s); !bytes.Equal(got, before) {
		t.Errorf("a second DeriveMirror changed the state: %s", got)
	}
	// The fixture is its own mirror.
	fixture := parse(t, string(read(t, "layouts.json")))
	before = marshal(t, fixture)
	DeriveMirror(fixture)
	if got := marshal(t, fixture); !bytes.Equal(got, before) {
		t.Errorf("the fixture's mirror isn't its open layout's:\n%s", got)
	}
}

func TestDeriveMirrorLeavesAStateWithoutLayouts(t *testing.T) {
	for _, text := range []string{
		`{"layout":"4","panes":[{"symbol":"X"}],"active":2,"settings":{"syncSymbol":true}}`,
		`{"layout":"4","panes":[{"symbol":"X"}],"layoutId":"A","layouts":{}}`,
		`{"layout":"4","layoutId":"A","layouts":{"A":7}}`,
	} {
		s := parse(t, text)
		DeriveMirror(s)
		if got := marshalCompact(t, s); string(got) != text {
			t.Errorf("%s became %s", text, got)
		}
	}
}

// A layoutId that names no layout: the layout opened last is open, and of those opened at the same time,
// or never, the one with the smallest id, wherever it is in the file.
func TestTheMirrorOfAStateWhoseLayoutIdNamesNothing(t *testing.T) {
	for text, want := range map[string]string{
		`{"layoutId":"gone","layouts":{"A":{"panes":[{"symbol":"a"}],"opened":5},"B":{"panes":[{"symbol":"b"}],"opened":9},"C":{"panes":[{"symbol":"c"}]}}}`:               "B",
		`{"layouts":{"C":{"panes":[{"symbol":"c"}]},"A":{"panes":[{"symbol":"a"}]},"B":{"panes":[{"symbol":"b"}]}}}`:                                                       "A",
		`{"layoutId":7,"layouts":{"C":{"panes":[{"symbol":"c"}],"opened":3},"odd":1,"B":{"panes":[{"symbol":"b"}],"opened":3},"A":{"panes":[{"symbol":"a"}],"opened":1}}}`: "B",
		`{"layoutId":"B","layouts":{"A":{"panes":[{"symbol":"a"}],"opened":9},"B":{"panes":[{"symbol":"b"}]}}}`:                                                            "B",
	} {
		s := parse(t, text)
		if id, ok := s.OpenLayoutID(); !ok || id != want {
			t.Errorf("%s: the open layout is %q; want %s", text, id, want)
		}
		DeriveMirror(s)
		if len(s.Panes) != 1 || *s.Panes[0].Symbol != strings.ToLower(want) {
			t.Errorf("%s: the mirror is %s", text, marshalCompact(t, s))
		}
	}
	if id, ok := parse(t, `{"layoutId":"A","layouts":{}}`).OpenLayoutID(); ok || id != "" {
		t.Errorf("a state without layouts has the open layout %q", id)
	}
}

func TestTheMirrorIsDerivedInTheSameUpdate(t *testing.T) {
	st, dir := layoutsStore(t)
	var got []Change
	st.Subscribe(func(c Change) { got = append(got, c) })
	st.Update("desktop", func(s *State) {
		a, _ := s.Layouts.Get("A")
		a.Panes = []Pane{{Symbol: ptr("A9")}, {Symbol: ptr("A8")}}
		a.Grid = ptr("2v")
		s.Layouts.Set("A", a)
	})
	want := []Change{{Origin: "desktop", Keys: []string{"layout", "layouts", "panes"}, IDs: map[string][]string{"layouts": {"A"}}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("heard %+v", got)
	}
	isJSON(t, "the mirror's panes", st.Get("panes"), `[{"symbol":"A9"},{"symbol":"A8"}]`)
	isJSON(t, "the mirror's grid", st.Get("layout"), `"2h"`)
	// Opening another layout is one change too, with the mirror of that one.
	got = nil
	st.Update("desktop", func(s *State) { s.LayoutID = ptr("B") })
	want = []Change{{Origin: "desktop", Keys: []string{"active", "layout", "layoutId", "panes", "settings"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("heard %+v", got)
	}
	isJSON(t, "the mirror's panes", st.Get("panes"), `[{"symbol":"B1"},{"symbol":"B2"}]`)
	isJSON(t, "the settings", st.Get("settings"), `{"theme":"dark","syncCrosshair":false,"syncSymbol":true}`)
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}
	isJSON(t, "the file", file(t, dir), string(st.Raw()))
}

func TestTwoLayoutsPatchedAtOnceKeepBoth(t *testing.T) {
	st, dir := layoutsStore(t)
	if err := st.Patch("http:page", patch{"layouts": json.RawMessage(`{"A":{"name":"page's","panes":[{"symbol":"P"}]}}`)}); err != nil {
		t.Fatal(err)
	}
	st.Update("desktop", func(s *State) {
		b, _ := s.Layouts.Get("B")
		b.Name = ptr("desktop's")
		s.Layouts.Set("B", b)
	})
	if got := layoutText(t, st, "A"); got != `{"name":"page's","panes":[{"symbol":"P"}]}` {
		t.Errorf("A is %s", got)
	}
	if got := layoutText(t, st, "B"); got != `{"name":"desktop's","layout":"2h","panes":[{"symbol":"B1"},{"symbol":"B2"}],"active":1,"sync":{"symbol":true,"crosshair":false}}` {
		t.Errorf("B is %s", got)
	}

	// And truly at once: the desktop's change comes while the page's patch is being written.
	oldRename := rename
	t.Cleanup(func() { rename = oldRename })
	once := false
	rename = func(from, to string) error {
		if !once {
			once = true
			st.Update("desktop", func(s *State) {
				b, _ := s.Layouts.Get("B")
				b.Name = ptr("during")
				s.Layouts.Set("B", b)
				s.Layouts.Set("C", Layout{Name: ptr("new")})
			})
		}
		return os.Rename(from, to)
	}
	if err := st.Patch("http:page", patch{"layouts": json.RawMessage(`{"A":{"name":"second"}}`)}); err != nil {
		t.Fatal(err)
	}
	if !once {
		t.Fatal("the write wasn't seen")
	}
	for id, want := range map[string]string{"A": `{"name":"second"}`, "C": `{"name":"new"}`,
		"B": `{"name":"during","layout":"2h","panes":[{"symbol":"B1"},{"symbol":"B2"}],"active":1,"sync":{"symbol":true,"crosshair":false}}`} {
		if got := layoutText(t, st, id); got != want {
			t.Errorf("%s is %s", id, got)
		}
	}
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}
	isJSON(t, "the file", file(t, dir), string(st.Raw()))
	isJSON(t, "the mirror's panes, of A, which has none now", st.Raw(), string(st.Raw()))
	if st.Get("panes") != nil {
		t.Errorf("the mirror keeps panes that the open layout no longer has: %s", st.Get("panes"))
	}
}

func TestAPatchOfAnotherLayoutLeavesTheMirror(t *testing.T) {
	st, _ := layoutsStore(t)
	var got []Change
	st.Subscribe(func(c Change) { got = append(got, c) })
	if err := st.Patch("http:page", patch{"layouts": json.RawMessage(`{"B":{"name":"b","layout":"3h","panes":[{"symbol":"N"}]}}`)}); err != nil {
		t.Fatal(err)
	}
	want := []Change{{Origin: "http:page", Keys: []string{"layouts"}, IDs: map[string][]string{"layouts": {"B"}}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("heard %+v", got)
	}
	isJSON(t, "the mirror", st.Pick([]string{"layout", "panes", "active", "settings"}),
		`{"layout":"1","panes":[{"symbol":"A1"}],"active":0,"settings":{"theme":"dark","syncCrosshair":true,"syncSymbol":false}}`)
}

func TestAStaleBrowserAfterASwitchDoesntTouchTheOtherLayout(t *testing.T) {
	st, dir := layoutsStore(t)
	// Today's browser loaded on A. The desktop opens B.
	st.Update("desktop", func(s *State) { s.LayoutID = ptr("B") })
	b := layoutText(t, st, "B")
	var got []Change
	st.Subscribe(func(c Change) { got = append(got, c) })
	// The browser's user changes a chart: it sends its panes, which were A's.
	if err := patchFrom(t, st, "A", `{"panes":[{"symbol":"A1","tf":"1h"}],"active":0}`); err != nil {
		t.Fatal(err)
	}
	if got := layoutText(t, st, "A"); got != `{"name":"a","layout":"s","panes":[{"symbol":"A1","tf":"1h"}],"active":0,"updated":1000}` {
		t.Errorf("A is %s", got)
	}
	if got := layoutText(t, st, "B"); got != b {
		t.Errorf("B changed: %s", got)
	}
	isJSON(t, "the mirror", st.Pick([]string{"layout", "panes", "active", "layoutId"}),
		`{"layout":"2v","panes":[{"symbol":"B1"},{"symbol":"B2"}],"active":1,"layoutId":"B"}`)
	want := []Change{{Origin: "http:browser", Keys: []string{"layouts"}, IDs: map[string][]string{"layouts": {"A"}}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("heard %+v", got)
	}
	isJSON(t, "the file", file(t, dir), string(st.Raw()))

	// Its other keys are saved as before, and its sync switches go to its own layout, not to the open one.
	if err := patchFrom(t, st, "A", `{"watchlists":{"Main":["X","Y"]},"settings":{"theme":"light","syncCrosshair":false,"syncSymbol":true}}`); err != nil {
		t.Fatal(err)
	}
	isJSON(t, "the watchlists", st.Get("watchlists"), `{"Main":["X","Y"]}`)
	isJSON(t, "the settings", st.Get("settings"), `{"theme":"light","syncCrosshair":false,"syncSymbol":true}`)
	if got := layoutText(t, st, "A"); got != `{"name":"a","layout":"s","panes":[{"symbol":"A1","tf":"1h"}],"active":0,"sync":{"symbol":true,"crosshair":false},"updated":1000}` {
		t.Errorf("A is %s", got)
	}
	if got := layoutText(t, st, "B"); got != b {
		t.Errorf("B changed: %s", got)
	}
}

func TestAHeaderlessPanesPatchIsRefusedOnceLayoutsExist(t *testing.T) {
	st, dir := layoutsStore(t)
	before := string(st.Raw())
	heard := 0
	st.Subscribe(func(Change) { heard++ })
	for _, body := range []string{`{"panes":[{"symbol":"Z"}]}`, `{"layout":"4"}`, `{"active":3}`, `{"watchlists":{},"panes":[]}`} {
		var p patch
		json.Unmarshal([]byte(body), &p)
		if err := st.Patch("http", p); !errors.Is(err, ErrStaleLayout) {
			t.Errorf("%s: %v", body, err)
		}
		if err := st.PatchIf("http", p, ""); !errors.Is(err, ErrStaleLayout) {
			t.Errorf("%s: %v", body, err)
		}
	}
	if got := string(st.Raw()); got != before || heard != 0 {
		t.Errorf("a refused patch changed the state: %s (%d changes)", got, heard)
	}
	isJSON(t, "the file", file(t, dir), twoLayouts)
	// A writer that knows layouts sends them, and its mirror keys count for nothing.
	mustPatch(t, st, `{"panes":[{"symbol":"Z"}],"layouts":{"A":{"name":"a","panes":[{"symbol":"A2"}]}}}`)
	isJSON(t, "the mirror's panes", st.Get("panes"), `[{"symbol":"A2"}]`)
	// And every other key is saved as before.
	mustPatch(t, st, `{"watchlists":{"Main":[]},"settings":{"theme":"light"}}`)
	isJSON(t, "the settings, with the open layout's sync", st.Get("settings"), `{"theme":"light","syncCrosshair":true,"syncSymbol":false}`)
}

func TestAHeaderlessPatchWithoutLayoutsIsAsBefore(t *testing.T) {
	delay(t, time.Hour)
	dir := t.TempDir()
	write(t, dir, `{"layout":"1","panes":[{"symbol":"X"}],"settings":{"theme":"dark"}}`)
	st := open(t, dir)
	var got []Change
	st.Subscribe(func(c Change) { got = append(got, c) })
	mustPatch(t, st, `{"layout":"4","panes":[{"symbol":"Y"}],"active":1}`)
	is(t, st, dir, `{"layout":"4","panes":[{"symbol":"Y"}],"active":1,"settings":{"theme":"dark"}}`)
	// A header names a layout that the sender loaded, and the state has none: its charts aren't these, and
	// the patch is refused (TestALayoutHeaderIsStaleOnceNoLayoutsAreLeft).
	if err := patchFrom(t, st, "A", `{"panes":[{"symbol":"Z"}]}`); !errors.Is(err, ErrStaleLayout) {
		t.Fatal(err)
	}
	if err := patchFrom(t, st, "", `{"panes":[{"symbol":"Z"}]}`); err != nil {
		t.Fatal(err)
	}
	is(t, st, dir, `{"layout":"4","panes":[{"symbol":"Z"}],"active":1,"settings":{"theme":"dark"}}`)
	// Empty layouts are none.
	mustPatch(t, st, `{"layouts":{}}`)
	mustPatch(t, st, `{"panes":[{"symbol":"W"}]}`)
	is(t, st, dir, `{"layout":"4","panes":[{"symbol":"W"}],"active":1,"settings":{"theme":"dark"},"layouts":{}}`)
	want := []Change{{Origin: "http", Keys: []string{"active", "layout", "panes"}}, {Origin: "http:browser", Keys: []string{"panes"}},
		{Origin: "http", Keys: []string{"layouts"}, IDs: map[string][]string{"layouts": {}}}, {Origin: "http", Keys: []string{"panes"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("heard %+v", got)
	}
}

func TestAPatchForALayoutThatIsGoneIsRefused(t *testing.T) {
	st, _ := layoutsStore(t)
	st.Update("desktop", func(s *State) {
		s.Layouts.Delete("A")
		s.LayoutID = ptr("B")
	})
	before := string(st.Raw())
	if err := patchFrom(t, st, "A", `{"panes":[{"symbol":"Z"}]}`); !errors.Is(err, ErrStaleLayout) {
		t.Errorf("a patch for a layout that is gone: %v", err)
	}
	if err := patchFrom(t, st, "never", `{"panes":[{"symbol":"Z"}]}`); !errors.Is(err, ErrStaleLayout) {
		t.Errorf("a patch for a layout that never was: %v", err)
	}
	if got := string(st.Raw()); got != before {
		t.Errorf("a refused patch changed the state: %s", got)
	}
	// Its other keys alone are still taken.
	if err := patchFrom(t, st, "A", `{"watchlists":{"Main":[]},"settings":{"theme":"light","syncSymbol":false}}`); err != nil {
		t.Fatal(err)
	}
	isJSON(t, "the settings, with the open layout's sync", st.Get("settings"), `{"theme":"light","syncCrosshair":false,"syncSymbol":true}`)
}

// The sender's layout is deleted while its patch is being written: the patch is refused after all, and the
// file doesn't keep it.
func TestALayoutDeletedDuringTheWriteRefusesTheBrowsersPatch(t *testing.T) {
	st, dir := layoutsStore(t)
	oldRename := rename
	t.Cleanup(func() { rename = oldRename })
	once := false
	rename = func(from, to string) error {
		if !once {
			once = true
			st.Update("desktop", func(s *State) {
				s.Layouts.Delete("A")
				s.LayoutID = ptr("B")
			})
		}
		return os.Rename(from, to)
	}
	if err := patchFrom(t, st, "A", `{"panes":[{"symbol":"Z"}]}`); !errors.Is(err, ErrStaleLayout) {
		t.Errorf("the patch: %v", err)
	}
	if layoutText(t, st, "A") != "" {
		t.Error("the deleted layout is back")
	}
	isJSON(t, "the file", file(t, dir), string(st.Raw()))
}

func TestTheChangeNamesTheLayoutIds(t *testing.T) {
	st, _ := layoutsStore(t)
	var got []Change
	st.Subscribe(func(c Change) { got = append(got, c) })
	mustPatch(t, st, `{"layouts":{"B":null,"C":{"name":"c"},"A":{"name":"a","layout":"s","panes":[{"symbol":"A1"}],"active":0}}}`)
	st.Update("desktop", func(s *State) { s.Watchlists.Set("Other", nil) })
	want := []Change{{Origin: "http", Keys: []string{"layouts"}, IDs: map[string][]string{"layouts": {"B", "C"}}},
		{Origin: "desktop", Keys: []string{"watchlists"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("heard %+v", got)
	}
	// A subscriber's copy is its own.
	got[0].IDs["layouts"][0] = "x"
	if c := got[0].Clone(); c.IDs["layouts"][1] != "C" {
		t.Errorf("%+v", c)
	}
}

func TestPickLayouts(t *testing.T) {
	st, _ := layoutsStore(t)
	isJSON(t, "one layout", st.PickLayouts([]string{"layouts", "layoutId"}, []string{"B", "gone"}),
		`{"layoutId":"A","layouts":{"B":{"name":"b","layout":"2h","panes":[{"symbol":"B1"},{"symbol":"B2"}],"active":1,"sync":{"symbol":true,"crosshair":false}}}}`)
	isJSON(t, "no layout", st.PickLayouts([]string{"layouts"}, []string{}), `{"layouts":{}}`)
	isJSON(t, "ids without the key", st.PickLayouts([]string{"layoutId"}, []string{"B"}), `{"layoutId":"A"}`)
	if got := st.PickLayouts([]string{"layouts"}, nil); !bytes.Equal(got, st.Pick([]string{"layouts"})) {
		t.Errorf("all layouts: %s", got)
	}
}

func TestTheBrowsersGridsTranslateBothWays(t *testing.T) {
	for _, pair := range [][2]string{{"1", "s"}, {"2v", "2h"}, {"2h", "2v"}, {"3", "3s"}, {"4", "4"}, {"6", "6"}, {"8", "8"}, {"16", "16c4"}} {
		grid, splits := GridOfBrowser(pair[0])
		if grid != pair[1] {
			t.Errorf("the browser's %s is %s; want %s", pair[0], grid, pair[1])
		}
		if back := BrowserGrid(pair[1]); back != pair[0] {
			t.Errorf("%s is the browser's %s; want %s", pair[1], back, pair[0])
		}
		if want := pair[0] == "3"; (splits != nil) != want {
			t.Errorf("the browser's %s has the splits %v", pair[0], splits)
		}
	}
	if _, splits := GridOfBrowser("3"); !slices.Equal(splits, []float64{2, 1, 1, 1}) {
		t.Errorf("the browser's 3 has the splits %v; want its columns 2 : 1", splits)
	}
}

func TestOtherGridIdsPassThrough(t *testing.T) {
	for _, id := range []string{"5s", "2-3-l", "zz", "", "3h", "16c8"} {
		if got := BrowserGrid(id); got != id {
			t.Errorf("BrowserGrid(%q) is %q", id, got)
		}
		if got, splits := GridOfBrowser(id); got != id || splits != nil {
			t.Errorf("GridOfBrowser(%q) is %q, %v", id, got, splits)
		}
	}
}

func TestTheMirrorWritesTheBrowsersGrid(t *testing.T) {
	st, _ := layoutsStore(t)
	for grid, want := range map[string]string{"2h": "2v", "2v": "2h", "s": "1", "3s": "3", "16c4": "16", "2-3": "2-3", "4": "4"} {
		st.Update("desktop", func(s *State) {
			a, _ := s.Layouts.Get("A")
			a.Grid = &grid
			s.Layouts.Set("A", a)
		})
		if got := string(st.Get("layout")); got != `"`+want+`"` {
			t.Errorf("layouts.A.layout %s gives the top-level layout %s; want %s", grid, got, want)
		}
	}
}

func TestABrowserPatchOfTheGridIsTranslated(t *testing.T) {
	st, _ := layoutsStore(t)
	if err := patchFrom(t, st, "A", `{"layout":"2h","panes":[{"symbol":"A1"},{"symbol":"A2"}]}`); err != nil {
		t.Fatal(err)
	}
	if got := layoutText(t, st, "A"); got != `{"name":"a","layout":"2v","panes":[{"symbol":"A1"},{"symbol":"A2"}],"active":0,"updated":1000}` {
		t.Errorf("A is %s", got)
	}
	isJSON(t, "the mirror's grid", st.Get("layout"), `"2h"`)
	// The browser's 3 has its columns 2 : 1.
	if err := patchFrom(t, st, "A", `{"layout":"3"}`); err != nil {
		t.Fatal(err)
	}
	if got := layoutText(t, st, "A"); got != `{"name":"a","layout":"3s","panes":[{"symbol":"A1"},{"symbol":"A2"}],"active":0,"splits":[2,1,1,1],"updated":1000}` {
		t.Errorf("A is %s", got)
	}
	// Another grid has no use for those weights.
	if err := patchFrom(t, st, "A", `{"layout":"4"}`); err != nil {
		t.Fatal(err)
	}
	if got := layoutText(t, st, "A"); got != `{"name":"a","layout":"4","panes":[{"symbol":"A1"},{"symbol":"A2"}],"active":0,"updated":1000}` {
		t.Errorf("A is %s", got)
	}
	// A grid of TradingView's that the browser shows in its nearest one comes back as it is, and the
	// layout keeps it, with its weights.
	st.Update("desktop", func(s *State) {
		a, _ := s.Layouts.Get("A")
		a.Grid, a.Splits = ptr("2-3"), []float64{1, 2}
		s.Layouts.Set("A", a)
	})
	if err := patchFrom(t, st, "A", `{"layout":"2-3","active":1}`); err != nil {
		t.Fatal(err)
	}
	if got := layoutText(t, st, "A"); got != `{"name":"a","layout":"2-3","panes":[{"symbol":"A1"},{"symbol":"A2"}],"active":1,"splits":[1,2],"updated":1000}` {
		t.Errorf("A is %s", got)
	}
	// A value that is no grid changes nothing.
	if err := patchFrom(t, st, "A", `{"layout":null,"panes":7,"active":"x"}`); err != nil {
		t.Fatal(err)
	}
	if got := layoutText(t, st, "A"); got != `{"name":"a","layout":"2-3","panes":[{"symbol":"A1"},{"symbol":"A2"}],"active":1,"splits":[1,2],"updated":1000}` {
		t.Errorf("A is %s", got)
	}
}

func TestTheMirrorsCrosshairIsOnWhenAbsent(t *testing.T) {
	s := parse(t, `{"layoutId":"A","layouts":{"A":{"panes":[]}}}`)
	DeriveMirror(s)
	if s.Settings == nil || !*s.Settings.SyncCrosshair || *s.Settings.SyncSymbol {
		t.Errorf("the settings are %s", marshalCompact(t, s))
	}
	s = parse(t, `{"settings":{"syncCrosshair":false},"layoutId":"A","layouts":{"A":{"sync":{"time":true}}}}`)
	DeriveMirror(s)
	if !*s.Settings.SyncCrosshair {
		t.Error("a sync that doesn't say has the crosshair off")
	}
}

// The browser shows as many charts as its grid has and saves only those. The layout's others stay.
func TestABrowsersShorterPanesKeepTheRest(t *testing.T) {
	st, _ := layoutsStore(t)
	st.Update("desktop", func(s *State) {
		a, _ := s.Layouts.Get("A")
		a.Grid = ptr("2h")
		a.Panes = []Pane{{Symbol: ptr("1")}, {Symbol: ptr("2")}, {Symbol: ptr("3")}, {Symbol: ptr("4")}}
		s.Layouts.Set("A", a)
	})
	if err := patchFrom(t, st, "A", `{"panes":[{"symbol":"1"},{"symbol":"two"}]}`); err != nil {
		t.Fatal(err)
	}
	a := layoutText(t, st, "A")
	if a != `{"name":"a","layout":"2h","panes":[{"symbol":"1"},{"symbol":"two"},{"symbol":"3"},{"symbol":"4"}],"active":0,"updated":1000}` {
		t.Errorf("A is %s", a)
	}
}

func TestABrowserPatchGoesToTheDraftWhenAutosaveIsOff(t *testing.T) {
	st, _ := layoutsStore(t)
	st.Update("desktop", func(s *State) { s.Settings.Autosave = ptr(false) })
	// A patch that changes nothing makes no draft.
	if err := patchFrom(t, st, "A", `{"panes":[{"symbol":"A1"}],"active":0,"layout":"1"}`); err != nil {
		t.Fatal(err)
	}
	if got := layoutText(t, st, "A"); got != `{"name":"a","layout":"s","panes":[{"symbol":"A1"}],"active":0}` {
		t.Errorf("A is %s", got)
	}
	if err := patchFrom(t, st, "A", `{"panes":[{"symbol":"A2"}]}`); err != nil {
		t.Fatal(err)
	}
	if got := layoutText(t, st, "A"); got != `{"name":"a","layout":"s","panes":[{"symbol":"A1"}],"active":0,"draft":{"layout":"s","panes":[{"symbol":"A2"}],"active":0}}` {
		t.Errorf("A is %s", got)
	}
	isJSON(t, "the mirror's panes, the draft's", st.Get("panes"), `[{"symbol":"A2"}]`)
	// With autosave back on, a patch that changes nothing leaves the draft, and the next edit saves the draft
	// with it, as the app's own edit does.
	st.Update("desktop", func(s *State) { s.Settings.Autosave = nil })
	if err := patchFrom(t, st, "A", `{"active":0}`); err != nil {
		t.Fatal(err)
	}
	if got := layoutText(t, st, "A"); got != `{"name":"a","layout":"s","panes":[{"symbol":"A1"}],"active":0,"draft":{"layout":"s","panes":[{"symbol":"A2"}],"active":0}}` {
		t.Errorf("A is %s", got)
	}
	if err := patchFrom(t, st, "A", `{"active":3}`); err != nil {
		t.Fatal(err)
	}
	if got := layoutText(t, st, "A"); got != `{"name":"a","layout":"s","panes":[{"symbol":"A2"}],"active":3,"updated":1000}` {
		t.Errorf("A is %s", got)
	}
}

func TestADrawingsPatchOnAStateWithLayoutsChangesOnlyDrawings(t *testing.T) {
	delay(t, time.Hour)
	dir := t.TempDir()
	write(t, dir, string(read(t, "layouts-unknown.json")))
	st := open(t, dir)
	var got []Change
	st.Subscribe(func(c Change) { got = append(got, c) })
	mustPatch(t, st, `{"drawings":{"S":[{"id":"a"}]}}`)
	mustPatch(t, st, `{"watchlists":{"Main":[]}}`)
	st.Update("desktop", func(s *State) { s.ActiveWatchlist = ptr("Other") })
	want := []Change{{Origin: "http", Keys: []string{"drawings"}}, {Origin: "http", Keys: []string{"watchlists"}},
		{Origin: "desktop", Keys: []string{"activeWatchlist"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("heard %+v", got)
	}
}

// A patch whose "layouts" isn't an object replaces them all, as it does with the drawings. The state from
// before it is kept beside the file.
func TestLayoutsThatAPatchReplacesByNullAreKeptInACopy(t *testing.T) {
	st, dir := layoutsStore(t)
	mustPatch(t, st, `{"layouts":{"A":null}}`)
	if got := kept(t, dir); len(got) != 0 {
		t.Fatalf("a layout deleted by its id left a copy: %q", got)
	}
	before := string(st.Raw())
	mustPatch(t, st, `{"layouts":null}`)
	isJSON(t, "the layouts", st.Get("layouts"), `null`)
	got := kept(t, dir)
	if len(got) != 1 {
		t.Fatalf("the copies are %q", got)
	}
	isJSON(t, "the copy", []byte(got[0]), before)
	// Without layouts the top-level charts are the state's again, and are saved as ever.
	mustPatch(t, st, `{"panes":[{"symbol":"Z"}]}`)
	isJSON(t, "the panes", st.Get("panes"), `[{"symbol":"Z"}]`)
}

// A state whose mirror isn't its open layout's, from a file edited by hand, is read as it is, and its
// first change puts the mirror right.
func TestAnOddMirrorIsPutRightByTheFirstChange(t *testing.T) {
	delay(t, time.Hour)
	dir := t.TempDir()
	const odd = `{"layout":5,"panes":[{"symbol":"stale"}],"layoutId":"A","layouts":{"A":{"layout":"2v","panes":[{"symbol":"A1"}]}}}`
	write(t, dir, odd)
	st := open(t, dir)
	isJSON(t, "the state as read", st.Raw(), odd)
	mustPatch(t, st, `{"watchlists":{}}`)
	is(t, st, dir, `{"layout":"2h","panes":[{"symbol":"A1"}],"watchlists":{},"settings":{"syncCrosshair":true,"syncSymbol":false},"layoutId":"A","layouts":{"A":{"layout":"2v","panes":[{"symbol":"A1"}]}}}`)
	if got := kept(t, dir); len(got) != 1 {
		t.Errorf("the state with the layout that was no grid id isn't kept: %q", got)
	}
}

// The shell edits the charts in the top-level keys, as on a state without layouts. On a state with layouts
// its edit is an edit of the open layout.
func TestTheDesktopsChartEditsGoIntoTheOpenLayout(t *testing.T) {
	st, dir := layoutsStore(t)
	var got []Change
	st.Subscribe(func(c Change) { got = append(got, c) })
	st.Update("desktop", func(s *State) { s.Panes[0].Symbol = ptr("NEW") })
	want := []Change{{Origin: "desktop", Keys: []string{"layouts", "panes"}, IDs: map[string][]string{"layouts": {"A"}}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("heard %+v", got)
	}
	isJSON(t, "the mirror's panes", st.Get("panes"), `[{"symbol":"NEW"}]`)
	isJSON(t, "A", []byte(layoutText(t, st, "A")), `{"name":"a","layout":"s","panes":[{"symbol":"NEW"}],"active":0,"updated":1000}`)
	b := layoutText(t, st, "B")
	// The two sync switches are the layout's too.
	st.Update("desktop", func(s *State) { s.Settings.SyncCrosshair = ptr(false); s.Settings.Theme = ptr("light") })
	isJSON(t, "the settings", st.Get("settings"), `{"theme":"light","syncCrosshair":false,"syncSymbol":false}`)
	isJSON(t, "A", []byte(layoutText(t, st, "A")), `{"name":"a","layout":"s","panes":[{"symbol":"NEW"}],"active":0,"sync":{"crosshair":false},"updated":1000}`)
	// The grid, in TradingView's id, and the active chart.
	st.Update("desktop", func(s *State) {
		s.Layout, s.Active = ptr("2v"), ptr(1)
		s.Panes = append(s.Panes, Pane{Symbol: ptr("TWO")})
	})
	isJSON(t, "A", []byte(layoutText(t, st, "A")), `{"name":"a","layout":"2h","panes":[{"symbol":"NEW"},{"symbol":"TWO"}],"active":1,"sync":{"crosshair":false},"updated":1000}`)
	isJSON(t, "the mirror's grid", st.Get("layout"), `"2v"`)
	if now := layoutText(t, st, "B"); now != b {
		t.Errorf("B is %s, and was %s", now, b)
	}
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}
	isJSON(t, "the file", file(t, dir), string(st.Raw()))
	if got := kept(t, dir); len(got) != 0 {
		t.Errorf("copies were kept: %q", got)
	}
}

// With autosave off the shell's edit is in the layout's draft, and an edit in the change that opens another
// layout is of the one that was open.
func TestTheDesktopsChartEditGoesIntoTheDraftAndTheLayoutThatWasOpen(t *testing.T) {
	st, _ := layoutsStore(t)
	st.Update("desktop", func(s *State) { s.Settings.Autosave = ptr(false) })
	st.Update("desktop", func(s *State) {
		s.Panes[0].Symbol = ptr("NEW")
		s.LayoutID = ptr("B")
	})
	isJSON(t, "A", []byte(layoutText(t, st, "A")), `{"name":"a","layout":"s","panes":[{"symbol":"A1"}],"active":0,`+
		`"draft":{"layout":"s","panes":[{"symbol":"NEW"}],"active":0}}`)
	isJSON(t, "the mirror's panes", st.Get("panes"), `[{"symbol":"B1"},{"symbol":"B2"}]`)
	// An edit of a layout itself isn't undone by the mirror from before it, nor is its sync.
	st.Update("desktop", func(s *State) {
		b, _ := s.Layouts.Get("B")
		b.Panes = []Pane{{Symbol: ptr("B9")}}
		b.Sync = &Sync{Symbol: ptr(false)}
		s.Layouts.Set("B", b)
	})
	isJSON(t, "the mirror's panes", st.Get("panes"), `[{"symbol":"B9"}]`)
	isJSON(t, "the settings", st.Get("settings"), `{"theme":"dark","syncCrosshair":true,"syncSymbol":false,"autosave":false}`)
}

// fourCharts is a state from before layouts.
const fourCharts = `{"layout":"4","panes":[{"symbol":"P1"},{"symbol":"P2"},{"symbol":"P3"},{"symbol":"P4"}],"active":2,` +
	`"settings":{"theme":"dark","syncSymbol":true}}`

// madeLayout is the id and the JSON of the one layout of the store that isn't among known.
func madeLayout(t *testing.T, st *Store, known ...string) (id, text string) {
	t.Helper()
	var all map[string]json.RawMessage
	if err := json.Unmarshal(st.Get("layouts"), &all); err != nil {
		t.Fatal(err)
	}
	for k, v := range all {
		if !slices.Contains(known, k) {
			if id != "" {
				t.Fatalf("the layouts are %s", st.Get("layouts"))
			}
			id, text = k, string(v)
		}
	}
	if len(id) != 8 {
		t.Fatalf("the layout made of the charts has the id %q: %s", id, st.Get("layouts"))
	}
	return id, text
}

const chartsAsALayout = `{"layout":"4","panes":[{"symbol":"P1"},{"symbol":"P2"},{"symbol":"P3"},{"symbol":"P4"}],"active":2,` +
	`"sync":{"symbol":true},"updated":1000,"opened":1000}`

func chartsStore(t *testing.T) (*Store, string) {
	t.Helper()
	delay(t, time.Hour)
	old := NowMS
	NowMS = func() float64 { return 1000 }
	t.Cleanup(func() { NowMS = old })
	dir := t.TempDir()
	write(t, dir, fourCharts)
	return open(t, dir), dir
}

// A program that follows docs/api.md sends a layout to a state that has none yet. The charts that the
// top-level keys had become a layout too, the open one, and the state from before is kept.
func TestAPatchThatAddsTheFirstLayoutKeepsTheCharts(t *testing.T) {
	st, dir := chartsStore(t)
	mustPatch(t, st, `{"layouts":{"X":{"name":"x"}}}`)
	id, text := madeLayout(t, st, "X")
	isJSON(t, "the layout of the charts", []byte(text), chartsAsALayout)
	is(t, st, dir, `{"layout":"4","panes":[{"symbol":"P1"},{"symbol":"P2"},{"symbol":"P3"},{"symbol":"P4"}],"active":2,`+
		`"settings":{"theme":"dark","syncCrosshair":true,"syncSymbol":true},"layoutId":"`+id+`","layouts":{"X":{"name":"x"},"`+id+`":`+chartsAsALayout+`}}`)
	got := kept(t, dir)
	if len(got) != 1 {
		t.Fatalf("%d copies are kept: %q", len(got), got)
	}
	isJSON(t, "the copy", []byte(got[0]), fourCharts)
	// From here on the state has layouts, and nothing more is made or kept.
	mustPatch(t, st, `{"layouts":{"Y":{"name":"y"}}}`)
	madeLayout(t, st, "X", "Y")
	if got := kept(t, dir); len(got) != 1 {
		t.Errorf("%d copies are kept", len(got))
	}
}

// The app's own migration puts the charts in a layout and names it in layoutId. Nothing is added to that,
// and a copy is kept all the same: the charts that the sender put in its layout are the sender's.
func TestAPatchThatNamesTheOpenLayoutAddsNone(t *testing.T) {
	st, dir := chartsStore(t)
	mustPatch(t, st, `{"layoutId":"X","layouts":{"X":{"name":"x","layout":"s","panes":[{"symbol":"X1"}]}}}`)
	is(t, st, dir, `{"layout":"1","panes":[{"symbol":"X1"}],"settings":{"theme":"dark","syncCrosshair":true,"syncSymbol":false},`+
		`"layoutId":"X","layouts":{"X":{"name":"x","layout":"s","panes":[{"symbol":"X1"}]}}}`)
	got := kept(t, dir)
	if len(got) != 1 {
		t.Fatalf("%d copies are kept: %q", len(got), got)
	}
	isJSON(t, "the copy", []byte(got[0]), fourCharts)
}

// A state without charts has nothing to make a layout of, or to keep.
func TestAFirstLayoutOnAStateWithoutCharts(t *testing.T) {
	delay(t, time.Hour)
	dir := t.TempDir()
	write(t, dir, `{"watchlists":{"Main":["X"]}}`)
	st := open(t, dir)
	mustPatch(t, st, `{"layouts":{"X":{"name":"x"}}}`)
	is(t, st, dir, `{"watchlists":{"Main":["X"]},"settings":{"syncCrosshair":true,"syncSymbol":false},"layouts":{"X":{"name":"x"}}}`)
	if got := kept(t, dir); len(got) != 0 {
		t.Errorf("copies were kept: %q", got)
	}
}

// Code of the app that makes a layout without the migration (layouts.Ensure) loses no charts either.
func TestAnUpdateThatAddsTheFirstLayoutKeepsTheCharts(t *testing.T) {
	st, _ := chartsStore(t)
	st.Update("desktop", func(s *State) {
		s.Layouts = NewOrdered[Layout]()
		s.Layouts.Set("X", Layout{Name: ptr("x")})
	})
	id, text := madeLayout(t, st, "X")
	isJSON(t, "the layout of the charts", []byte(text), chartsAsALayout)
	isJSON(t, "layoutId", st.Get("layoutId"), `"`+id+`"`)
	isJSON(t, "the mirror's panes", st.Get("panes"), `[{"symbol":"P1"},{"symbol":"P2"},{"symbol":"P3"},{"symbol":"P4"}]`)
	// With the open layout named, the charts are where the code put them.
	st, _ = chartsStore(t)
	st.Update("desktop", func(s *State) {
		s.Layouts = NewOrdered[Layout]()
		s.Layouts.Set("X", Layout{Name: ptr("x"), Panes: []Pane{{Symbol: ptr("X1")}}})
		s.LayoutID = ptr("X")
	})
	isJSON(t, "the layouts", st.Get("layouts"), `{"X":{"name":"x","panes":[{"symbol":"X1"}]}}`)
}

// A version from before layouts kept "layouts" as a key it didn't know and edited the top-level charts. The
// next change here shows the open layout's charts again, and the state with that edit is kept.
func TestChartsEditedByAnOlderVersionAreKeptInACopy(t *testing.T) {
	const edited = `{"layout":"1","panes":[{"symbol":"OLDER"}],"active":0,"settings":{"syncCrosshair":true,"syncSymbol":false},` +
		`"layoutId":"A","layouts":{"A":{"layout":"s","panes":[{"symbol":"A1"}],"active":0}}}`
	for name, change := range map[string]func(t *testing.T, st *Store){
		"a patch": func(t *testing.T, st *Store) { mustPatch(t, st, `{"watchlists":{"Main":["X"]}}`) },
		"an update": func(t *testing.T, st *Store) {
			st.Update("desktop", func(s *State) { s.ActiveWatchlist = ptr("Main") })
		},
	} {
		t.Run(name, func(t *testing.T) {
			delay(t, time.Hour)
			quiet(t)
			dir := t.TempDir()
			write(t, dir, edited)
			st := open(t, dir)
			change(t, st)
			if err := st.Flush(); err != nil {
				t.Fatal(err)
			}
			isJSON(t, "the mirror's panes", st.Get("panes"), `[{"symbol":"A1"}]`)
			got := kept(t, dir)
			if len(got) != 1 {
				t.Fatalf("%d copies are kept: %q", len(got), got)
			}
			isJSON(t, "the copy", []byte(got[0]), edited)
			// Once: the mirror is the layout's from here on.
			mustPatch(t, st, `{"watchlistShowAll":true}`)
			if got := kept(t, dir); len(got) != 1 {
				t.Errorf("%d copies are kept", len(got))
			}
		})
	}
	// A state whose mirror is its layout's keeps nothing.
	st, dir := layoutsStore(t)
	mustPatch(t, st, `{"watchlistShowAll":true}`)
	if got := kept(t, dir); len(got) != 0 {
		t.Errorf("copies were kept: %q", got)
	}
}

func TestSameButSync(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{`{"theme":"dark","syncSymbol":true,"x":1}`, `{"theme":"dark","syncCrosshair":false,"x":1}`, true},
		{`{"theme":"dark"}`, `{"theme":"dark"}`, true},
		{`{"theme":"dark","syncSymbol":true}`, `{"theme":"light","syncSymbol":true}`, false},
		{`{"theme":"dark"}`, `{"theme":"dark","x":1}`, false},
		{`{"theme":"dark"}`, ``, false},
		{`7`, `7`, false},
	} {
		if got := SameButSync(json.RawMessage(c.a), json.RawMessage(c.b)); got != c.want {
			t.Errorf("SameButSync(%s, %s) is %v", c.a, c.b, got)
		}
	}
}
