package state

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

// desktopWork is what the desktop app puts into layout A after today's browser loaded it: an indicator, a
// compare with its options, pane heights, a sync group and a drawing of the chart alone, autosave off, new
// drawings synced in the layout, and A's symbol sync on.
func desktopWork(st *Store) {
	st.Update("desktop", func(s *State) {
		a, _ := s.Layouts.Get("A")
		a.Panes[0].TF = ptr("1h")
		a.Panes[0].Indicators = []Indicator{{UID: ptr("r"), ID: ptr("rsi")}}
		a.Panes[0].Compare = []string{"ETH"}
		opts := NewOrdered[CompareOpt]()
		opts.Set("ETH", CompareOpt{Scale: ptr("price")})
		a.Panes[0].CompareOpts = opts
		heights := NewOrdered[float64]()
		heights.Set("", 3)
		heights.Set("r", 1)
		a.Panes[0].Heights = &PaneHeights{ByOwner: heights}
		a.Panes[0].SyncGroup = ptr("g1")
		a.Panes[0].Drawings = []Drawing{{ID: ptr("own1")}}
		a.Sync = &Sync{Symbol: ptr(true)}
		s.Layouts.Set("A", a)
		s.Settings.Autosave = ptr(false)
		s.Settings.DrawingsSync = ptr("layout")
	})
}

const workedPane = `"indicators":[{"uid":"r","id":"rsi"}],"compare":["ETH"],"compareOpts":{"ETH":{"scale":"price"}},"heights":{"":3,"r":1},"syncGroup":"g1","drawings":[{"id":"own1"}]`

// Finding 1 of the state audit. Today's browser loaded layout A, and the desktop app has worked on it
// since. The browser's user changes the interval and the theme: only those two change.
func TestABrowsersChangedFieldsKeepTheDesktopsWork(t *testing.T) {
	st, dir := layoutsStore(t)
	desktopWork(st)
	if err := patchFrom(t, st, "A", `{"panesChanged":{"0":{"tf":"4h"}},"settingsChanged":{"theme":"light"}}`); err != nil {
		t.Fatal(err)
	}
	// Autosave is off, so the chart's edit is in the draft, and the saved copy is as the desktop left it.
	want := `{"name":"a","layout":"s","panes":[{"symbol":"A1","tf":"1h",` + workedPane + `}],"active":0,"sync":{"symbol":true},` +
		`"draft":{"layout":"s","panes":[{"symbol":"A1","tf":"4h",` + workedPane + `}],"active":0,"sync":{"symbol":true}}}`
	isJSON(t, "A", []byte(layoutText(t, st, "A")), want)
	isJSON(t, "the settings", st.Get("settings"), `{"theme":"light","syncCrosshair":true,"syncSymbol":true,"autosave":false,"drawingsSync":"layout"}`)
	isJSON(t, "the file", file(t, dir), string(st.Raw()))
	if got := st.Get("panesChanged"); got != nil {
		t.Errorf("the state keeps panesChanged: %s", got)
	}
	if got := st.Get("settingsChanged"); got != nil {
		t.Errorf("the state keeps settingsChanged: %s", got)
	}
}

func TestChangedSettingsCountMemberByMember(t *testing.T) {
	delay(t, time.Hour)
	dir := t.TempDir()
	write(t, dir, `{"settings":{"theme":"dark","bars":500,"csv":{"sep":";"},"autosave":false}}`)
	st := open(t, dir)
	// null removes a member, and a member that nobody here knows is set like any other.
	mustPatch(t, st, `{"settingsChanged":{"theme":"light","bars":null,"newer":{"x":1}}}`)
	is(t, st, dir, `{"settings":{"theme":"light","csv":{"sep":";"},"autosave":false,"newer":{"x":1}}}`)
	// A state without settings gets them, and one that isn't asked to change stays without.
	dir = t.TempDir()
	write(t, dir, `{"layout":"1"}`)
	st = open(t, dir)
	mustPatch(t, st, `{"settingsChanged":{}}`)
	is(t, st, dir, `{"layout":"1"}`)
	mustPatch(t, st, `{"settingsChanged":{"theme":"light"}}`)
	is(t, st, dir, `{"layout":"1","settings":{"theme":"light"}}`)
	// On a state with layouts the two sync switches are the sender's layout's.
	st, _ = layoutsStore(t)
	if err := patchFrom(t, st, "B", `{"settingsChanged":{"syncCrosshair":true,"utc":true}}`); err != nil {
		t.Fatal(err)
	}
	isJSON(t, "B", []byte(layoutText(t, st, "B")), `{"name":"b","layout":"2h","panes":[{"symbol":"B1"},{"symbol":"B2"}],"active":1,"sync":{"symbol":true,"crosshair":true},"updated":1000}`)
	isJSON(t, "the settings, with the open layout's sync", st.Get("settings"), `{"theme":"dark","utc":true,"syncCrosshair":true,"syncSymbol":false}`)
}

func TestChangedPanesCountByIndexAndField(t *testing.T) {
	delay(t, time.Hour)
	dir := t.TempDir()
	write(t, dir, `{"layout":"2v","panes":[{"symbol":"X","tf":"1h","log":true,"newer":1},{"symbol":"Y","drawings":[{"id":"d"}]}],"active":0}`)
	st := open(t, dir)
	// On a state without layouts the charts are the top-level ones.
	mustPatch(t, st, `{"panesChanged":{"1":{"symbol":"Z"},"0":{"tf":"4h","log":null}}}`)
	is(t, st, dir, `{"layout":"2v","panes":[{"symbol":"X","tf":"4h","newer":1},{"symbol":"Z","drawings":[{"id":"d"}]}],"active":0}`)
	// A chart after the last one is added, with the fields that aren't null. One further on isn't: the
	// list would get a chart that nobody made.
	mustPatch(t, st, `{"panesChanged":{"2":{"symbol":"N","tf":"1D","log":null},"5":{"symbol":"far"}}}`)
	is(t, st, dir, `{"layout":"2v","panes":[{"symbol":"X","tf":"4h","newer":1},{"symbol":"Z","drawings":[{"id":"d"}]},{"symbol":"N","tf":"1D"}],"active":0}`)
	// What isn't a chart's index or its fields changes nothing.
	mustPatch(t, st, `{"panesChanged":{"x":{"symbol":"no"},"-1":{"symbol":"no"},"01":{"symbol":"no"},"0":7}}`)
	mustPatch(t, st, `{"panesChanged":[{"symbol":"no"}]}`)
	is(t, st, dir, `{"layout":"2v","panes":[{"symbol":"X","tf":"4h","newer":1},{"symbol":"Z","drawings":[{"id":"d"}]},{"symbol":"N","tf":"1D"}],"active":0}`)
	// A state without charts gets its first.
	dir = t.TempDir()
	write(t, dir, `{}`)
	st = open(t, dir)
	mustPatch(t, st, `{"panesChanged":{"0":{"symbol":"first"}}}`)
	is(t, st, dir, `{"panes":[{"symbol":"first"}]}`)
}

// The browser shows as many charts as its grid has. Going from one chart to two it sends the second, and
// the layout's chart at that index, which the desktop left beyond the grid, keeps what the browser didn't send.
func TestChangedPanesInALayout(t *testing.T) {
	st, _ := layoutsStore(t)
	st.Update("desktop", func(s *State) {
		a, _ := s.Layouts.Get("A")
		a.Panes = []Pane{{Symbol: ptr("A1")}, {Symbol: ptr("old"), Drawings: []Drawing{{ID: ptr("d")}}}, {Symbol: ptr("third")}}
		s.Layouts.Set("A", a)
	})
	if err := patchFrom(t, st, "A", `{"layout":"2v","panesChanged":{"1":{"symbol":"new","tf":"1h"}}}`); err != nil {
		t.Fatal(err)
	}
	isJSON(t, "A", []byte(layoutText(t, st, "A")), `{"name":"a","layout":"2h","panes":[{"symbol":"A1"},{"symbol":"new","tf":"1h","drawings":[{"id":"d"}]},{"symbol":"third"}],"active":0,"updated":1000}`)
	// Without a layout to put them in the changed charts are refused, as whole ones are.
	before := string(st.Raw())
	for _, layout := range []string{"", "gone"} {
		if err := patchFrom(t, st, layout, `{"panesChanged":{"0":{"symbol":"Z"}}}`); !errors.Is(err, ErrStaleLayout) {
			t.Errorf("from the layout %q: %v", layout, err)
		}
	}
	if got := string(st.Raw()); got != before {
		t.Errorf("a refused patch changed the state: %s", got)
	}
	// A change that changes nothing writes nothing.
	if err := patchFrom(t, st, "A", `{"panesChanged":{"0":{"symbol":"A1"}}}`); err != nil {
		t.Fatal(err)
	}
	if got := string(st.Raw()); got != before {
		t.Errorf("the state changed: %s", got)
	}
}

// Finding 10 of the state audit. A browser loaded layout B, which was deleted, and then the last layout
// was too: the charts that stayed in the top-level keys aren't B's, and B's don't replace them.
func TestALayoutHeaderIsStaleOnceNoLayoutsAreLeft(t *testing.T) {
	st, dir := layoutsStore(t)
	st.Update("desktop", func(s *State) {
		a, _ := s.Layouts.Get("A")
		a.Panes = []Pane{{Symbol: ptr("KEEP")}}
		s.Layouts.Set("A", a)
		s.Layouts.Delete("B")
	})
	st.Update("desktop", func(s *State) { s.Layouts, s.LayoutID = nil, nil })
	before := string(st.Raw())
	for _, body := range []string{`{"panes":[{"symbol":"FROM-B"}]}`, `{"panesChanged":{"0":{"symbol":"FROM-B"}}}`, `{"layout":"4"}`, `{"active":1}`} {
		if err := patchFrom(t, st, "B", body); !errors.Is(err, ErrStaleLayout) {
			t.Errorf("%s: %v", body, err)
		}
	}
	if got := string(st.Raw()); got != before {
		t.Errorf("a refused patch changed the state: %s", got)
	}
	isJSON(t, "the charts", st.Get("panes"), `[{"symbol":"KEEP"}]`)
	// Its other keys are saved as before, and a sender that names no layout still writes the charts.
	if err := patchFrom(t, st, "B", `{"watchlists":{"Main":[]}}`); err != nil {
		t.Fatal(err)
	}
	mustPatch(t, st, `{"panes":[{"symbol":"OWN"}]}`)
	isJSON(t, "the charts", st.Get("panes"), `[{"symbol":"OWN"}]`)
	isJSON(t, "the file", file(t, dir), string(st.Raw()))
}

// Finding 2 of the state audit, the server's part. The page opens B, which writes B's "opened" alone, and
// sends B whole with the copy it started from. What the desktop drew in B meanwhile stays.
func TestALayoutWithItsBaseIsMergedIntoTheStoredOne(t *testing.T) {
	st, dir := layoutsStore(t)
	const b = `{"name":"b","layout":"2h","panes":[{"symbol":"B1"},{"symbol":"B2"}],"active":1,"sync":{"symbol":true,"crosshair":false}}`
	st.Update("desktop", func(s *State) {
		l, _ := s.Layouts.Get("B")
		l.Panes[0].Drawings = []Drawing{{ID: ptr("own1")}}
		drawn := NewOrdered[[]Drawing]()
		drawn.Set("B1", []Drawing{{ID: ptr("in1")}})
		l.Drawings = drawn
		s.Layouts.Set("B", l)
	})
	opened := `{"name":"b","layout":"2h","panes":[{"symbol":"B1"},{"symbol":"B2"}],"active":1,"sync":{"symbol":true,"crosshair":false},"opened":5}`
	mustPatch(t, st, `{"layoutId":"B","layouts":{"B":`+opened+`},"layoutsFrom":{"B":[`+b+`]}}`)
	isJSON(t, "B", []byte(layoutText(t, st, "B")), `{"name":"b","layout":"2h","panes":[{"symbol":"B1","drawings":[{"id":"own1"}]},{"symbol":"B2"}],"active":1,`+
		`"sync":{"symbol":true,"crosshair":false},"drawings":{"B1":[{"id":"in1"}]},"opened":5}`)
	isJSON(t, "the mirror's panes", st.Get("panes"), `[{"symbol":"B1","drawings":[{"id":"own1"}]},{"symbol":"B2"}]`)
	if got := st.Get("layoutsFrom"); got != nil {
		t.Errorf("the state keeps layoutsFrom: %s", got)
	}
	isJSON(t, "the file", file(t, dir), string(st.Raw()))
}

// A layout that was deleted here stays deleted: an edit of it that comes with the copy it was made from is
// dropped, and the rest of its patch is taken.
func TestAnEditOfADeletedLayoutIsDropped(t *testing.T) {
	st, _ := layoutsStore(t)
	const a = `{"name":"a","layout":"s","panes":[{"symbol":"A1"}],"active":0}`
	st.Update("desktop", func(s *State) {
		s.Layouts.Delete("A")
		s.LayoutID = ptr("B")
	})
	mustPatch(t, st, `{"watchlists":{"Main":["new"]},"layouts":{"A":{"name":"mine","layout":"s","panes":[{"symbol":"A1"}],"active":0}},"layoutsFrom":{"A":[`+a+`]}}`)
	if got := layoutText(t, st, "A"); got != "" {
		t.Errorf("the deleted layout is back: %s", got)
	}
	isJSON(t, "the watchlists", st.Get("watchlists"), `{"Main":["new"]}`)
	// Also when it was the last one.
	st.Update("desktop", func(s *State) { s.Layouts, s.LayoutID = nil, nil })
	mustPatch(t, st, `{"layouts":{"A":{"name":"mine"}},"layoutsFrom":{"A":[`+a+`]}}`)
	if st.Get("layouts") != nil || st.Get("layoutId") != nil {
		t.Errorf("the state has layouts again: %s", st.Raw())
	}
	// A layout that its sender made, and that the server may never have had, comes with null among its
	// bases and is made.
	mustPatch(t, st, `{"layouts":{"N":{"name":"new"}},"layoutsFrom":{"N":[null]}}`)
	isJSON(t, "N", []byte(layoutText(t, st, "N")), `{"name":"new"}`)
}

// After a PATCH that got no answer the sender doesn't know whether the server has it. It sends the layout
// with both copies it may be an edit of, and what it took back since is taken back whichever arrived.
func TestALayoutWithSeveralBases(t *testing.T) {
	const a = `{"name":"a","layout":"s","panes":[{"symbol":"A1"}],"active":0}`
	const one = `{"name":"one","layout":"s","panes":[{"symbol":"A1","drawings":[{"id":"x"}]}],"active":0}`
	for _, arrived := range []bool{false, true} {
		st, _ := layoutsStore(t)
		if arrived {
			mustPatch(t, st, `{"layouts":{"A":`+one+`},"layoutsFrom":{"A":[`+a+`]}}`)
		}
		st.Update("desktop", func(s *State) {
			l, _ := s.Layouts.Get("A")
			l.Active = ptr(3)
			s.Layouts.Set("A", l)
		})
		// The name is back, the drawing is gone again, and the chart has another interval.
		mustPatch(t, st, `{"layouts":{"A":{"name":"a","layout":"s","panes":[{"symbol":"A1","tf":"4h"}],"active":0}},"layoutsFrom":{"A":[`+a+`,`+one+`]}}`)
		isJSON(t, "A", []byte(layoutText(t, st, "A")), `{"name":"a","layout":"s","panes":[{"symbol":"A1","tf":"4h"}],"active":3}`)
	}
}

// A layout without a base replaces the stored one, as before: a page from before layouts were merged sends that.
func TestALayoutWithoutABaseReplacesTheStoredOne(t *testing.T) {
	st, _ := layoutsStore(t)
	mustPatch(t, st, `{"layouts":{"A":{"name":"whole"},"B":null}}`)
	isJSON(t, "the layouts", st.Get("layouts"), `{"A":{"name":"whole"}}`)
	var p patch
	json.Unmarshal([]byte(`{"layouts":{"A":{"name":"x"}},"layoutsFrom":7}`), &p)
	if err := st.Patch("http", p); err != nil {
		t.Fatal(err)
	}
	isJSON(t, "the layouts", st.Get("layouts"), `{"A":{"name":"x"}}`)
}
