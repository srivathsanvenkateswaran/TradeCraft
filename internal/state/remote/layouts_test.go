package remote

import (
	"encoding/json"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"tradecraft/internal/state"
)

// withLayouts is a server's state with the layouts A, which is open, and B. Its mirror is A's.
const withLayouts = `{"layout":"1","panes":[{"symbol":"A1"}],"active":0,"watchlists":{"Main":["X"]},` +
	`"settings":{"theme":"dark","syncCrosshair":true,"syncSymbol":false},"layoutId":"A","layouts":{` +
	`"A":{"name":"a","layout":"s","panes":[{"symbol":"A1"}],"active":0},` +
	`"B":{"name":"b","layout":"2h","panes":[{"symbol":"B1"},{"symbol":"B2"}],"active":1,"sync":{"symbol":true}}}}`

const (
	layoutA = `{"name":"a","layout":"s","panes":[{"symbol":"A1"}],"active":0}`
	layoutB = `{"name":"b","layout":"2h","panes":[{"symbol":"B1"},{"symbol":"B2"}],"active":1,"sync":{"symbol":true}}`
)

// packed is the "layouts" and "layoutsFrom" of a PATCH with one layout and the copies that it is an edit
// of, as the page sends them: without most of what they have in common (state.PackLayout).
func packed(id, layout string, copies ...string) string {
	var cs []json.RawMessage
	for _, c := range copies {
		cs = append(cs, json.RawMessage(c))
	}
	l, cs := state.PackLayout(json.RawMessage(layout), cs)
	texts := make([]string, len(cs))
	for i, c := range cs {
		texts[i] = string(c)
	}
	return `"layouts":{"` + id + `":` + string(l) + `},"layoutsFrom":{"` + id + `":[` + strings.Join(texts, ",") + `]}`
}

// retitle gives a layout of the page another name, as an edit of that layout alone.
func retitle(s *Store, id, name string) {
	s.Update("page", func(st *state.State) {
		l, _ := st.Layouts.Get(id)
		l.Name = &name
		st.Layouts.Set(id, l)
	})
}

// AskedLayouts is the layouts that each State call since the page loaded asked for, nil for all.
func (f *fakeServer) AskedLayouts() [][]string {
	f.tr.settle()
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][]string{}, f.askedLayouts[1:]...)
}

func TestTheSaverSendsOnlyTheChangedLayout(t *testing.T) {
	s, srv, clock, _ := page(t, withLayouts)
	heard := hear(s)
	retitle(s, "B", "mine")
	heardIs(t, heard, state.Change{Origin: "page", Keys: []string{"layouts"}, IDs: map[string][]string{"layouts": {"B"}}})
	clock.Advance(400 * ms)
	// Of the layout and the copy it is an edit of, what differs: the rest is the same in both, and stays.
	sent(t, srv, `{"layouts":{"B":{"name":"mine"}},"layoutsFrom":{"B":[{"name":"b"}]}}`)
	srv.Let(1)
	same(t, "the server", srv.Stored(), view(s))
	// A new layout goes alone too, with the id of the open one when the page opens it.
	s.Update("page", func(st *state.State) {
		st.Layouts.Set("C", state.Layout{Name: ptr("c"), Panes: []state.Pane{{Symbol: ptr("C1")}}})
		st.LayoutID = ptr("C")
	})
	clock.Advance(400 * ms)
	if got := srv.Patches()[1]; !strings.Contains(got, `"layoutId":"C"`) || !strings.Contains(got, `"layouts":{"C":{"name":"c","panes":[{"symbol":"C1"}]}}`) ||
		strings.Contains(got, `"panes":[{"symbol":"C1"}],"`) || strings.Contains(got, `"A"`) {
		t.Errorf("the PATCH is %s", got)
	}
	srv.Let(1)
	same(t, "the server", srv.Stored(), view(s))
	if !s.Leave() {
		t.Error("the page isn't at rest")
	}
}

func TestADeletedLayoutIsSentAsNull(t *testing.T) {
	s, srv, clock, _ := page(t, withLayouts)
	s.Update("page", func(st *state.State) { st.Layouts.Delete("B") })
	clock.Advance(400 * ms)
	sent(t, srv, `{"layouts":{"B":null}}`)
	srv.Let(1)
	same(t, "the server", srv.Stored(), view(s))
	if strings.Contains(srv.Stored(), `"B"`) || !strings.Contains(srv.Stored(), `"A":`+layoutA) {
		t.Errorf("the server has %s", srv.Stored())
	}
}

// As a symbol's drawings after a PATCH that failed: nobody knows what the server has of the layout, so it
// is sent again, whatever it is by then.
func TestAFailedLayoutPatchIsSentAgain(t *testing.T) {
	s, srv, clock, said := page(t, withLayouts)
	retitle(s, "A", "one")
	clock.Advance(400 * ms)
	srv.Lose(1, errors.New("no answer")) // it arrived
	retitle(s, "A", "a")                 // and the page's user takes the edit back
	clock.Advance(5 * sec)
	// The second time with both copies that the layout may be an edit of: the server's from before the
	// PATCH that failed, and that PATCH's.
	one := strings.Replace(layoutA, `"name":"a"`, `"name":"one"`, 1)
	sent(t, srv, `{`+packed("A", one, layoutA)+`}`, `{`+packed("A", layoutA, layoutA, one)+`}`)
	srv.Let(1)
	same(t, "the server", srv.Stored(), withLayouts)
	same(t, "the page", view(s), withLayouts)
	if len(*said) != 1 {
		t.Errorf("said %q", *said)
	}
	// A layout that the failed PATCH removed is removed again.
	s.Update("page", func(st *state.State) { st.Layouts.Delete("B") })
	clock.Advance(400 * ms)
	srv.Fail(1, errors.New("no server"))
	clock.Advance(5 * sec)
	if got := srv.Patches(); len(got) != 4 || got[3] != `{"layouts":{"B":null}}` {
		t.Errorf("the PATCHes are %q", got)
	}
	srv.Let(1)
	same(t, "the server", srv.Stored(), view(s))
}

func TestThePageSendsNoMirrorKeys(t *testing.T) {
	s, srv, clock, _ := page(t, withLayouts)
	heard := hear(s)
	// The page changes the open layout's charts. Its view has the mirror, as the server's will.
	s.Update("page", func(st *state.State) {
		a, _ := st.Layouts.Get("A")
		a.Grid, a.Panes, a.Active = ptr("2h"), []state.Pane{{Symbol: ptr("A1")}, {Symbol: ptr("A2")}}, ptr(1)
		st.Layouts.Set("A", a)
	})
	heardIs(t, heard, state.Change{Origin: "page", Keys: []string{"active", "layout", "layouts", "panes"}, IDs: map[string][]string{"layouts": {"A"}}})
	s.View(func(st *state.State) {
		if *st.Layout != "2v" || len(st.Panes) != 2 || *st.Active != 1 {
			t.Errorf("the page's mirror is %s", compact(st))
		}
	})
	clock.Advance(400 * ms)
	sent(t, srv, `{`+packed("A", `{"name":"a","layout":"2h","panes":[{"symbol":"A1"},{"symbol":"A2"}],"active":1}`, layoutA)+`}`)
	srv.Let(1)
	same(t, "the server", srv.Stored(), view(s))
	// Opening another layout sends its id alone: the sync switches that today's browser reads are the
	// layout's, and the server derives them as the page did.
	s.Update("page", func(st *state.State) { st.LayoutID = ptr("B") })
	s.View(func(st *state.State) {
		if !*st.Settings.SyncSymbol {
			t.Errorf("the page's mirror is %s", compact(st))
		}
	})
	clock.Advance(400 * ms)
	if got := srv.Patches()[1]; got != `{"layoutId":"B"}` {
		t.Errorf("the PATCH is %s", got)
	}
	srv.Let(1)
	same(t, "the server", srv.Stored(), view(s))
	if !s.Leave() {
		t.Error("the page isn't at rest")
	}
}

// The page is on A. An event says that another layout was opened elsewhere: the mirror is that layout's
// now. The page's next edit of A is still an edit of A, and is all it sends.
func TestThePagesEditAfterASwitchElsewhereStaysInItsLayout(t *testing.T) {
	s, srv, clock, _ := page(t, withLayouts)
	srv.Set(`{"layoutId":"B"}`)
	s.RemoteChange(state.Change{Origin: "desktop", Keys: []string{"active", "layout", "layoutId", "panes", "settings"}})
	same(t, "the page", view(s), srv.Stored())
	s.View(func(st *state.State) {
		if *st.LayoutID != "B" || len(st.Panes) != 2 || !*st.Settings.SyncSymbol {
			t.Errorf("the page's mirror is %s", compact(st))
		}
	})
	s.Update("page", func(st *state.State) {
		a, _ := st.Layouts.Get("A")
		a.Panes = []state.Pane{{Symbol: ptr("A9")}}
		st.Layouts.Set("A", a)
	})
	clock.Advance(400 * ms)
	sent(t, srv, `{`+packed("A", `{"name":"a","layout":"s","panes":[{"symbol":"A9"}],"active":0}`, layoutA)+`}`)
	srv.Let(1)
	same(t, "the server", srv.Stored(), view(s))
	if got := srv.Stored(); !strings.Contains(got, `"B":`+layoutB) || !strings.Contains(got, `"panes":[{"symbol":"B1"},{"symbol":"B2"}],"active":1,"watchlists"`) {
		t.Errorf("B or the mirror changed: %s", got)
	}

	// And when the page hasn't heard of the switch yet: its edit of A is sent as A all the same, the
	// server's mirror stays B's, and the page's follows when the event comes.
	s, srv, clock, _ = page(t, withLayouts)
	srv.Set(`{"layoutId":"B"}`)
	retitle(s, "A", "still a")
	clock.Advance(400 * ms)
	sent(t, srv, `{`+packed("A", strings.Replace(layoutA, `"name":"a"`, `"name":"still a"`, 1), layoutA)+`}`)
	srv.Let(1)
	s.RemoteChange(state.Change{Origin: "desktop", Keys: []string{"active", "layout", "layoutId", "panes", "settings"}})
	same(t, "the server", srv.Stored(), view(s))
	if got := srv.Stored(); !strings.Contains(got, `"layoutId":"B"`) || !strings.Contains(got, `"B":`+layoutB) {
		t.Errorf("the server has %s", got)
	}
	clock.Advance(60 * sec)
	if got := srv.Patches(); len(got) != 1 {
		t.Errorf("the page sent more: %q", got)
	}
}

// The page has edited A and not sent it when an event says that B changed. It asks for B alone, takes it
// in, and sends its A.
//
// The rule for one layout edited on both sides was "the later edit wins", for the whole layout: the page's
// A stayed as it was and replaced the server's. That was chosen for names and grids. A layout holds its
// charts' indicators and drawings by now, so the rule holds for a field that both sides changed, here the
// name, and no longer for the rest of the layout: what only the other side changed, here the active chart,
// stays (state.MergeLayout).
func TestARemoteEditOfBKeepsThePagesUnsentA(t *testing.T) {
	mine := strings.Replace(layoutA, `"name":"a"`, `"name":"mine"`, 1)
	s, srv, clock, _ := page(t, withLayouts)
	retitle(s, "A", "mine")
	heard := hear(s)
	// Elsewhere B is edited, and A too, whose event is still on its way.
	theirs := `{"name":"theirs","layout":"s","panes":[{"symbol":"A1"}],"active":2}`
	srv.Set(`{"layouts":{"B":{"name":"theirs"},"A":` + theirs + `}}`)
	s.RemoteChange(state.Change{Origin: "desktop", Keys: []string{"layouts"}, IDs: map[string][]string{"layouts": {"B"}}})
	askedIs(t, srv, []string{"layouts"})
	if got := srv.AskedLayouts(); !reflect.DeepEqual(got, [][]string{{"B"}}) {
		t.Errorf("the page asked for the layouts %q; want B alone", got)
	}
	heardIs(t, heard, state.Change{Origin: "desktop", Keys: []string{"layouts"}, IDs: map[string][]string{"layouts": {"B"}}})
	s.View(func(st *state.State) {
		a, _ := st.Layouts.Get("A")
		b, _ := st.Layouts.Get("B")
		if *a.Name != "mine" || *b.Name != "theirs" || b.Panes != nil {
			t.Errorf("the page has %s", compact(st))
		}
	})
	clock.Advance(400 * ms)
	sent(t, srv, `{`+packed("A", mine, layoutA)+`}`)
	srv.Let(1)
	// The server has put the page's name over its A, and A's event brings the page the rest.
	merged := `"A":{"name":"mine","layout":"s","panes":[{"symbol":"A1"}],"active":2}`
	if !strings.Contains(srv.Stored(), merged) {
		t.Errorf("the server has %s", srv.Stored())
	}
	s.RemoteChange(state.Change{Origin: "desktop", Keys: []string{"layouts"}, IDs: map[string][]string{"layouts": {"A"}}})
	same(t, "the server", srv.Stored(), view(s))

	// With an event that names A too, the page's unsent edit of A still stays and is sent: of the name,
	// which both changed, the later edit wins.
	s, srv, clock, _ = page(t, withLayouts)
	retitle(s, "A", "mine")
	srv.Set(`{"layouts":{"B":{"name":"theirs"},"A":` + theirs + `}}`)
	s.RemoteChange(state.Change{Origin: "desktop", Keys: []string{"layouts"}, IDs: map[string][]string{"layouts": {"A", "B"}}})
	clock.Advance(400 * ms)
	sent(t, srv, `{`+packed("A", strings.TrimPrefix(merged, `"A":`), theirs)+`}`)
	srv.Let(1)
	same(t, "the server", srv.Stored(), view(s))
	if !strings.Contains(srv.Stored(), `"B":{"name":"theirs"}`) || !strings.Contains(srv.Stored(), merged) {
		t.Errorf("the server has %s", srv.Stored())
	}
}

func TestFetchAsksOnlyTheChangedLayouts(t *testing.T) {
	s, srv, _, _ := page(t, withLayouts)
	heard := hear(s)
	srv.Set(`{"layouts":{"B":null,"C":{"name":"c"}},"watchlists":{"Main":[]}}`)
	s.RemoteChange(state.Change{Origin: "http:other", Keys: []string{"layouts", "watchlists"}, IDs: map[string][]string{"layouts": {"B", "C"}}})
	askedIs(t, srv, []string{"layouts", "watchlists"})
	if got := srv.AskedLayouts(); !reflect.DeepEqual(got, [][]string{{"B", "C"}}) {
		t.Errorf("the page asked for the layouts %q", got)
	}
	same(t, "the page", view(s), srv.Stored())
	heardIs(t, heard, state.Change{Origin: "http:other", Keys: []string{"layouts", "watchlists"}, IDs: map[string][]string{"layouts": {"B", "C"}}})
	// An event without ids, of an earlier server, asks for all of them.
	srv.Set(`{"layouts":{"C":{"name":"again"}}}`)
	s.Remote("http:other", []string{"layouts"})
	if got := srv.AskedLayouts(); !reflect.DeepEqual(got, [][]string{{"B", "C"}, nil}) {
		t.Errorf("the page asked for the layouts %q", got)
	}
	same(t, "the page", view(s), srv.Stored())
	// A layout that is open and changes elsewhere brings its mirror along.
	srv.Set(`{"layouts":{"A":{"name":"a","layout":"2v","panes":[{"symbol":"N1"},{"symbol":"N2"}]}}}`)
	s.RemoteChange(state.Change{Origin: "desktop", Keys: []string{"active", "layout", "layouts", "panes"}, IDs: map[string][]string{"layouts": {"A"}}})
	same(t, "the page", view(s), srv.Stored())
	s.View(func(st *state.State) {
		if *st.Layout != "2h" || len(st.Panes) != 2 || st.Active != nil {
			t.Errorf("the page's mirror is %s", compact(st))
		}
	})
	if !s.Leave() {
		t.Error("the page isn't at rest")
	}
}

// A layout that is being sent when the event of a change to it comes is asked for after the PATCH.
func TestARemoteLayoutDuringItsPatch(t *testing.T) {
	s, srv, clock, _ := page(t, withLayouts)
	retitle(s, "B", "mine")
	clock.Advance(400 * ms)
	srv.Set(`{"layouts":{"B":{"name":"theirs"}}}`)
	s.RemoteChange(state.Change{Origin: "desktop", Keys: []string{"layouts"}, IDs: map[string][]string{"layouts": {"B"}}})
	if got := srv.AskedLayouts(); len(got) != 1 {
		t.Fatalf("asked %q", got)
	}
	srv.Let(1) // the page's PATCH arrives after the desktop's change
	if got := srv.AskedLayouts(); !reflect.DeepEqual(got, [][]string{{"B"}, {"B"}}) {
		t.Errorf("the page asked for the layouts %q; want B again after the PATCH", got)
	}
	same(t, "the server", srv.Stored(), view(s))
	if !strings.Contains(view(s), `"name":"mine"`) {
		t.Errorf("the page has %s", view(s))
	}
}

// The server got layouts while the page was open, and the page hasn't heard. Its PATCH of the top-level
// charts is refused. It asks for everything, and from then on sends no mirror keys: its edit of the charts
// goes into the layout that was made of them (TestAnUnsentChartEditGoesIntoTheLayoutMadeOfItsCharts).
func TestAPageThatHasntHeardOfLayoutsAsksWhenItsPatchIsRefused(t *testing.T) {
	const before = `{"layout":"1","panes":[{"symbol":"A1"}],"active":0,"watchlists":{"Main":["X"]}}`
	s, srv, clock, said := page(t, before)
	srv.Set(`{"layoutId":"A","layouts":{"A":` + layoutA + `}}`) // the desktop app's first layout edit
	set(s, `{"panes":[{"symbol":"mine"}],"watchlists":{"Main":["X","Y"]}}`)
	clock.Advance(400 * ms)
	srv.Let(1) // refused: the charts are in layouts now
	if got := srv.Asked(); len(got) != 1 || got[0] != nil {
		t.Errorf("the page asked for %q; want everything", got)
	}
	if len(*said) != 1 {
		t.Errorf("said %q", *said)
	}
	clock.Advance(5 * sec)
	got := srv.Patches()
	if len(got) != 2 {
		t.Fatalf("the PATCHes are %q", got)
	}
	same(t, "the PATCH", untimed(got[1]), `{"watchlists":{"Main":["X","Y"]},`+packed("A", `{"name":"a","layout":"s","panes":[{"symbol":"mine"}],"active":0}`, layoutA)+`}`)
	srv.Let(1)
	same(t, "the server", srv.Stored(), view(s))
	if !s.Leave() {
		t.Error("the page isn't at rest")
	}
}

func TestLayoutsGoOnlyToAServerThatMergesThem(t *testing.T) {
	old := Health{DataDir: "/d", DataDirID: "d1", DrawingsBySymbol: true, DrawingsRev: true}
	if err := checkServer(old, "d1"); err == nil || !OtherServer(err) {
		t.Errorf("a server that would replace all the layouts by one: %v", err)
	}
	s, srv, clock, said := page(t, withLayouts)
	srv.health = old
	retitle(s, "A", "mine")
	clock.Advance(400 * ms)
	sent(t, srv)
	if len(*said) != 1 || !strings.HasPrefix((*said)[0], "an earlier version of TradeCraft is running") {
		t.Errorf("said %q", *said)
	}
}

func TestABrokenLayoutEditIsUndone(t *testing.T) {
	s, srv, clock, said := page(t, withLayouts)
	s.Update("page", func(st *state.State) {
		a, _ := st.Layouts.Get("A")
		a.Extra = map[string]json.RawMessage{"x": json.RawMessage("{")}
		st.Layouts.Set("A", a)
	})
	if len(*said) != 1 {
		t.Errorf("said %q", *said)
	}
	same(t, "the page", view(s), withLayouts)
	clock.Advance(60 * sec)
	sent(t, srv)
}

// untimed is a PATCH without the times that the page wrote its layouts at.
func untimed(body string) string {
	return regexp.MustCompile(`,"(updated|opened)":\d+`).ReplaceAllString(body, "")
}

// The shell in the page edits the charts in the top-level keys, as on a state without layouts. On a state
// with layouts that is an edit of the open layout, which is what the page sends.
func TestThePagesChartEditGoesIntoTheOpenLayout(t *testing.T) {
	s, srv, clock, said := page(t, withLayouts)
	heard := hear(s)
	s.Update("page", func(st *state.State) { st.Panes[0].Symbol = ptr("NEW") })
	heardIs(t, heard, state.Change{Origin: "page", Keys: []string{"layouts", "panes"}, IDs: map[string][]string{"layouts": {"A"}}})
	s.View(func(st *state.State) {
		if *st.Panes[0].Symbol != "NEW" {
			t.Errorf("the page's mirror is %s", compact(st))
		}
	})
	clock.Advance(400 * ms)
	got := srv.Patches()
	if len(got) != 1 {
		t.Fatalf("the PATCHes are %q", got)
	}
	const shown = `{"name":"a","layout":"s","panes":[{"symbol":"NEW"}],"active":0}`
	same(t, "the PATCH", untimed(got[0]), `{`+packed("A", shown, layoutA)+`}`)
	srv.Let(1)
	same(t, "the server", srv.Stored(), view(s))
	// A sync switch and the grid, with a setting that isn't the layout's: of the settings, the theme goes.
	s.Update("page", func(st *state.State) {
		st.Settings.SyncCrosshair, st.Settings.Theme = ptr(false), ptr("light")
		st.Layout = ptr("16")
	})
	clock.Advance(400 * ms)
	const wide = `{"name":"a","layout":"16c4","panes":[{"symbol":"NEW"}],"active":0,"sync":{"crosshair":false}}`
	same(t, "the PATCH", untimed(srv.Patches()[1]), `{"settingsChanged":{"theme":"light"},`+packed("A", wide, shown)+`}`)
	srv.Let(1)
	same(t, "the server", srv.Stored(), view(s))
	// A sync switch alone is the layout's alone.
	s.Update("page", func(st *state.State) { st.Settings.SyncSymbol = ptr(true) })
	clock.Advance(400 * ms)
	same(t, "the PATCH", untimed(srv.Patches()[2]), `{`+packed("A", `{"name":"a","layout":"16c4","panes":[{"symbol":"NEW"}],"active":0,"sync":{"symbol":true,"crosshair":false}}`, wide)+`}`)
	srv.Let(1)
	same(t, "the server", srv.Stored(), view(s))
	if !s.Leave() || len(*said) != 0 {
		t.Errorf("the page isn't at rest, or said %q", *said)
	}
}

// The theme was changed elsewhere and the page hasn't heard of it yet. Opening a layout changes the two
// sync switches in the page's settings, and its settings with the old theme aren't sent for that.
func TestOpeningALayoutDoesntSendTheSettings(t *testing.T) {
	s, srv, clock, _ := page(t, withLayouts)
	srv.Set(`{"settings":{"theme":"light","syncCrosshair":true,"syncSymbol":false}}`)
	s.Update("page", func(st *state.State) { st.LayoutID = ptr("B") })
	clock.Advance(400 * ms)
	sent(t, srv, `{"layoutId":"B"}`)
	srv.Let(1)
	if got := srv.Stored(); !strings.Contains(got, `"settings":{"theme":"light","syncCrosshair":true,"syncSymbol":true}`) || !strings.Contains(got, `"layoutId":"B"`) {
		t.Errorf("the server has %s", got)
	}
	// The page learns of the theme, and the two agree.
	s.Remote("desktop", []string{"settings"})
	same(t, "the page", view(s), srv.Stored())
	if !s.Leave() {
		t.Error("the page isn't at rest")
	}
}

// The page makes the first layout of a state that keeps its charts in the top-level keys, without saying
// which is open. The charts become a layout of their own, and the server gets both with its id.
func TestThePagesFirstLayoutKeepsTheCharts(t *testing.T) {
	s, srv, clock, _ := page(t, `{"layout":"2v","panes":[{"symbol":"P1"},{"symbol":"P2"}],"active":1,"settings":{"theme":"dark"}}`)
	s.Update("page", func(st *state.State) {
		st.Layouts = state.NewOrdered[state.Layout]()
		st.Layouts.Set("X", state.Layout{Name: ptr("x")})
	})
	var id string
	s.View(func(st *state.State) {
		id = *st.LayoutID
		l, _ := st.Layouts.Get(id)
		if id == "X" || len(l.Panes) != 2 || *l.Grid != "2h" || len(st.Panes) != 2 || *st.Layout != "2v" {
			t.Errorf("the page has %s", compact(st))
		}
	})
	clock.Advance(400 * ms)
	srv.Let(1)
	same(t, "the server", srv.Stored(), view(s))
	if got := srv.Patches(); len(got) != 1 || !strings.Contains(got[0], `"layoutId":"`+id+`"`) || strings.Contains(got[0], `"panes":[{"symbol":"P1"},{"symbol":"P2"}],"active":1,"settings"`) {
		t.Errorf("the PATCHes are %q", got)
	}
}
