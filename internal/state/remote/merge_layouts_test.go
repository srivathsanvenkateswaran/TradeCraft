package remote

import (
	"errors"
	"strings"
	"testing"

	"tradecraft/internal/state"
)

// Finding 2 of the state audit. The page opens B, which writes B's "opened" alone. The desktop app draws
// on B before the page's PATCH leaves, and the page hasn't heard of it. The drawing stays.
func TestOpeningALayoutKeepsWhatWasDrawnInItElsewhere(t *testing.T) {
	s, srv, clock, _ := page(t, withLayouts)
	s.Update("page", func(st *state.State) {
		b, _ := st.Layouts.Get("B")
		b.Opened = ptr(5.0)
		st.Layouts.Set("B", b)
		st.LayoutID = ptr("B")
	})
	drawn := strings.Replace(layoutB, `{"symbol":"B1"}`, `{"symbol":"B1","drawings":[{"id":"own1"}]}`, 1)
	drawn = strings.TrimSuffix(drawn, "}") + `,"drawings":{"B1":[{"id":"in1"}]}}`
	srv.Set(`{"layouts":{"B":` + drawn + `}}`)
	clock.Advance(400 * ms)
	srv.Let(1)
	want := strings.TrimSuffix(drawn, "}") + `,"opened":5}`
	if got := srv.Stored(); !strings.Contains(got, `"B":`+want) || !strings.Contains(got, `"layoutId":"B"`) {
		t.Errorf("the server has %s\nwant B as %s", got, want)
	}
	// The event comes, and the page shows the drawing too.
	s.RemoteChange(state.Change{Origin: "desktop", Keys: []string{"layouts"}, IDs: map[string][]string{"layouts": {"B"}}})
	same(t, "the page", view(s), srv.Stored())
	clock.Advance(60 * sec)
	if got := srv.Patches(); len(got) != 1 {
		t.Errorf("the page sent more: %q", got)
	}
}

// The same with no time limit: the page's edits of A and B wait while its saves fail. Meanwhile the
// desktop app draws on B and deletes A. When the server is back, B has the drawing and the page's edit, A
// stays deleted, and the page says that its edit of A wasn't saved, by A's name: A isn't the layout it shows.
func TestEditsThatWaitedForTheServerAreMergedWhenItIsBack(t *testing.T) {
	for _, first := range []string{"the save", "the resync"} {
		s, srv, clock, said := page(t, withLayouts)
		retitle(s, "A", "mine")
		retitle(s, "B", "mine too")
		clock.Advance(400 * ms)
		srv.Fail(1, errors.New("no server"))
		drawn := strings.Replace(layoutB, `{"symbol":"B1"}`, `{"symbol":"B1","drawings":[{"id":"own1"}]}`, 1)
		srv.Set(`{"layoutId":"B","layouts":{"A":null,"B":` + drawn + `}}`)
		if first == "the resync" {
			s.Resync()
			same(t, first+": the page's B", layoutOn(s, "B"), strings.Replace(drawn, `"name":"b"`, `"name":"mine too"`, 1))
		}
		clock.Advance(5 * sec)
		srv.Let(1)
		if first == "the save" {
			s.Resync()
		}
		if got := srv.Stored(); strings.Contains(got, `"A":`) || !strings.Contains(got, `"B":`+strings.Replace(drawn, `"name":"b"`, `"name":"mine too"`, 1)) {
			t.Errorf("%s first: the server has %s", first, got)
		}
		same(t, first+": the page", view(s), srv.Stored())
		clock.Advance(60 * sec)
		same(t, first+": the page", view(s), srv.Stored())
		if !s.Leave() {
			t.Errorf("%s first: the page isn't at rest", first)
		}
		// Whichever came first: the page dropped the edit when it heard of the deletion, or the server did
		// when the PATCH arrived after it, and the page learnt that from the next answer.
		if !(len(*said) == 2 && (*said)[1] == `The layout "mine" was deleted in another window, so the change to it wasn't saved.`) {
			t.Errorf("%s first: said %q", first, *said)
		}
	}
}

// layoutOn is the JSON of one layout of the page.
func layoutOn(s *Store, id string) string {
	s.track.(*track).settle()
	s.mu.Lock()
	defer s.mu.Unlock()
	return string(s.now.layouts[id])
}

// The page has an unsent edit of A when it hears that A changed elsewhere. It shows theirs with its own
// edit, and sends that with the copy it is an edit of.
func TestAnUnsentLayoutEditIsMergedWithTheServers(t *testing.T) {
	s, srv, clock, _ := page(t, withLayouts)
	s.Update("page", func(st *state.State) {
		a, _ := st.Layouts.Get("A")
		a.Panes[0].TF = ptr("4h")
		st.Layouts.Set("A", a)
	})
	theirs := `{"name":"a","layout":"s","panes":[{"symbol":"A1","indicators":[{"uid":"r","id":"rsi"}]}],"active":0,"sync":{"time":true}}`
	srv.Set(`{"layouts":{"A":` + theirs + `}}`)
	heard := hear(s)
	s.RemoteChange(state.Change{Origin: "desktop", Keys: []string{"layouts", "panes"}, IDs: map[string][]string{"layouts": {"A"}}})
	want := `{"name":"a","layout":"s","panes":[{"symbol":"A1","tf":"4h","indicators":[{"uid":"r","id":"rsi"}]}],"active":0,"sync":{"time":true}}`
	same(t, "the page's A", layoutOn(s, "A"), want)
	heardIs(t, heard, state.Change{Origin: "desktop", Keys: []string{"layouts", "panes"}, IDs: map[string][]string{"layouts": {"A"}}})
	clock.Advance(400 * ms)
	sent(t, srv, `{`+packed("A", want, theirs)+`}`)
	srv.Let(1)
	same(t, "the server", srv.Stored(), view(s))
	if !s.Leave() {
		t.Error("the page isn't at rest")
	}
}

// A layout that the page made goes with null for the copy it is an edit of, and is made on the server,
// also after a PATCH with it that failed.
func TestANewLayoutIsMadeOnTheServer(t *testing.T) {
	s, srv, clock, _ := page(t, withLayouts)
	s.Update("page", func(st *state.State) { st.Layouts.Set("C", state.Layout{Name: ptr("c")}) })
	clock.Advance(400 * ms)
	sent(t, srv, `{"layouts":{"C":{"name":"c"}},"layoutsFrom":{"C":[null]}}`)
	srv.Fail(1, errors.New("no server"))
	retitle(s, "C", "see")
	clock.Advance(5 * sec)
	if got := srv.Patches(); len(got) != 2 || got[1] != `{"layouts":{"C":{"name":"see"}},"layoutsFrom":{"C":[null,{"name":"c"}]}}` {
		t.Errorf("the PATCHes are %q", got)
	}
	srv.Let(1)
	same(t, "the server", srv.Stored(), view(s))
	if !strings.Contains(srv.Stored(), `"C":{"name":"see"}`) {
		t.Errorf("the server has %s", srv.Stored())
	}
}

// Finding 11 of the state audit. The page edits a chart of a state without layouts. Before that is sent
// the desktop app makes the first layouts: one of the charts as they were, and one for a new tab, which is
// the open one. The page's edit goes into the layout made of its charts, and the page stays on that one.
func TestAnUnsentChartEditGoesIntoTheLayoutMadeOfItsCharts(t *testing.T) {
	const before = `{"layout":"2v","panes":[{"symbol":"P1","tf":"1h"},{"symbol":"P2"}],"active":1,"settings":{"theme":"dark"},"watchlists":{"Main":["X"]}}`
	const old = `{"layout":"2h","panes":[{"symbol":"P1","tf":"1h"},{"symbol":"P2"}],"active":1,"updated":7,"opened":7}`
	const tab = `{"layout":"s","panes":[{"symbol":"P2","tf":"1D"}],"active":0,"updated":8,"opened":8}`
	for _, how := range []string{"the event", "the refusal"} {
		s, srv, clock, _ := page(t, before)
		s.Update("page", func(st *state.State) { st.Panes[0].Symbol = ptr("MINE") })
		srv.Set(`{"layoutId":"new","layouts":{"old":` + old + `,"new":` + tab + `}}`)
		if how == "the event" {
			s.RemoteChange(state.Change{Origin: "desktop", Keys: []string{"active", "layout", "layoutId", "layouts", "panes", "settings"}})
		}
		for range 3 {
			clock.Advance(5 * sec)
			for srv.Waiting() {
				srv.Let(1)
			}
		}
		same(t, how+": the server", srv.Stored(), view(s))
		got := untimed(srv.Stored())
		if !strings.Contains(got, `"old":{"layout":"2h","panes":[{"symbol":"MINE","tf":"1h"},{"symbol":"P2"}],"active":1}`) ||
			!strings.Contains(got, `"new":`+untimed(tab)) || !strings.Contains(got, `"layoutId":"old"`) {
			t.Errorf("%s: the server has %s", how, got)
		}
		s.View(func(st *state.State) {
			if id, _ := st.OpenLayoutID(); id != "old" || *st.Panes[0].Symbol != "MINE" {
				t.Errorf("%s: the page shows %s", how, compact(st))
			}
		})
		if !s.Leave() {
			t.Errorf("%s: the page isn't at rest", how)
		}
	}
}
