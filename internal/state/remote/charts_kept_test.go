package remote

import (
	"errors"
	"strings"
	"testing"

	"tradecraft/internal/state"
)

// chartsOnly is a state from before layouts, as a page loads it.
const chartsOnly = `{"layout":"1","panes":[{"symbol":"P1","tf":"1h"}],"active":0,"settings":{"theme":"dark"}}`

// layoutsMade is the event of the desktop app making the state's first layouts.
func layoutsMade(ids ...string) state.Change {
	return state.Change{Origin: "desktop", Keys: []string{"layouts", "layoutId", "panes", "layout", "active", "settings"}, IDs: map[string][]string{"layouts": ids}}
}

// A page that was loaded before the state had layouts, and that has changed nothing, hears that there are
// two by now and that the owner has gone on to the second. It wrote "layoutId" to open the layout of its
// own charts, which moved today's browser and every page loaded after that back to it. A page whose user
// did nothing writes nothing.
func TestAnIdlePageOpensNoLayout(t *testing.T) {
	for _, how := range []string{"a resync", "the event"} {
		s, srv, c, said := page(t, chartsOnly)
		srv.Set(`{"layoutId":"new","layouts":{"old":{"layout":"s","panes":[{"symbol":"P1","tf":"1h"}],"active":0,"opened":7},` +
			`"new":{"layout":"s","panes":[{"symbol":"GOLD"}],"active":0,"opened":900}}}`)
		if how == "a resync" {
			s.Resync()
		} else {
			s.RemoteChange(layoutsMade("old", "new"))
		}
		settle(srv, c)
		if got := srv.Patches(); len(got) != 0 || len(*said) != 0 {
			t.Errorf("after %s the page sent %q and said %q", how, got, *said)
		}
		if !strings.Contains(srv.Stored(), `"layoutId":"new"`) {
			t.Errorf("after %s the server is %s", how, srv.Stored())
		}
		same(t, "the page after "+how, view(s), srv.Stored())
	}
}

// The page's user changes a chart's symbol. Before that is sent, the charts are moved into a layout
// elsewhere, and the one layout there is has other charts than the page's: it was not made of them, or was
// edited since. The page took the only layout for its own, and its symbol went over that layout's. The edit
// is of charts that are nowhere now: it is dropped, and the page says so.
func TestAnEditOfChartsThatAreInNoLayoutIsDropped(t *testing.T) {
	s, srv, c, said := page(t, chartsOnly)
	s.Update("page", func(st *state.State) { st.Panes[0].Symbol = ptr("MINE") })
	const gold = `{"name":"gold","layout":"s","panes":[{"symbol":"GOLD","tf":"1D"}],"active":0}`
	srv.Set(`{"layoutId":"g","layouts":{"g":` + gold + `}}`)
	s.RemoteChange(layoutsMade("g"))
	settle(srv, c)
	if got := srv.Stored(); !strings.Contains(got, `"g":`+gold) {
		t.Errorf("the server is %s", got)
	}
	same(t, "the page", view(s), srv.Stored())
	if len(*said) != 1 || (*said)[0] != ErrChartsDropped.Error() {
		t.Errorf("said %q", *said)
	}
	if got := srv.Patches(); len(got) != 0 {
		t.Errorf("sent %q", got)
	}
}

// The same with the layout that was made of the page's charts: the edit goes into it, field by field, and
// the page opens it, in one PATCH.
func TestAnUnsentChartEditGoesIntoTheLayoutOfItsCharts(t *testing.T) {
	s, srv, c, said := page(t, chartsOnly)
	s.Update("page", func(st *state.State) { st.Panes[0].TF = ptr("4h") })
	srv.Set(`{"layoutId":"new","layouts":{"old":{"layout":"s","panes":[{"symbol":"P1","tf":"1h"}],"active":0,"opened":7},` +
		`"new":{"layout":"s","panes":[{"symbol":"GOLD"}],"active":0,"opened":9}}}`)
	s.RemoteChange(layoutsMade("old", "new"))
	settle(srv, c)
	got := srv.Stored()
	if !strings.Contains(got, `"old":{"layout":"s","panes":[{"symbol":"P1","tf":"4h"}]`) || !strings.Contains(got, `"layoutId":"old"`) ||
		!strings.Contains(got, `"panes":[{"symbol":"GOLD"}]`) {
		t.Errorf("the server is %s", got)
	}
	same(t, "the page", view(s), srv.Stored())
	if len(*said) != 0 || len(srv.Patches()) != 1 {
		t.Errorf("said %q, sent %q", *said, srv.Patches())
	}
}

// A PATCH with the page's edit of a chart never arrives, and the page is told nothing. Then the desktop app
// makes the layouts. The page no longer knew what charts the server had, so with two layouts the edit went
// into neither, and with one every field of the page's chart counted as its edit: the interval was all it
// had changed, and the symbol chosen in the desktop app went back too. The page keeps the charts from
// before the PATCH, and looks for the layout made of those.
func TestTheChartsFromBeforeAFailedPatchAreKept(t *testing.T) {
	for _, layouts := range []string{"two", "one, edited since"} {
		for _, how := range []string{"the event", "the refusal"} {
			s, srv, c, said := page(t, chartsOnly)
			s.Update("page", func(st *state.State) { st.Panes[0].TF = ptr("4h") })
			c.Advance(400 * ms)
			srv.Fail(1, errors.New("no answer"))
			body := `{"layoutId":"new","layouts":{"old":{"layout":"s","panes":[{"symbol":"P1","tf":"1h"}],"active":0,"opened":7},` +
				`"new":{"layout":"s","panes":[{"symbol":"GOLD"}],"active":0,"opened":9}}}`
			if layouts != "two" {
				body = `{"layoutId":"old","layouts":{"old":{"layout":"s","panes":[{"symbol":"DESK","tf":"1h","indicators":[{"uid":"r","id":"rsi"}]}],"active":0,"opened":7}}}`
			}
			srv.Set(body)
			if how == "the event" {
				s.RemoteChange(layoutsMade())
			}
			settle(srv, c)
			got, what := srv.Stored(), layouts+", "+how
			if layouts == "two" {
				if !strings.Contains(got, `"old":{"layout":"s","panes":[{"symbol":"P1","tf":"4h"}]`) || !strings.Contains(got, `"layoutId":"old"`) {
					t.Errorf("%s: the server is %s", what, got)
				}
				if len(*said) != 1 { // the PATCH that failed
					t.Errorf("%s: said %q", what, *said)
				}
			} else {
				if !strings.Contains(got, `"panes":[{"symbol":"DESK","tf":"1h","indicators":[{"uid":"r","id":"rsi"}]}]`) {
					t.Errorf("%s: the server is %s", what, got)
				}
				if len(*said) != 2 || (*said)[1] != ErrChartsDropped.Error() {
					t.Errorf("%s: said %q", what, *said)
				}
			}
			same(t, what+": the page", view(s), srv.Stored())
			if !s.Leave() {
				t.Errorf("%s: the page isn't at rest", what)
			}
		}
	}
}

// When the PATCH did arrive and only its answer was lost, the layout was made of the charts with the edit
// in them: nothing is left to put in, and nothing is said.
func TestAChartEditThatArrivedBeforeTheLayoutsWereMade(t *testing.T) {
	s, srv, c, said := page(t, chartsOnly)
	s.Update("page", func(st *state.State) { st.Panes[0].TF = ptr("4h") })
	c.Advance(400 * ms)
	srv.Lose(1, errors.New("no answer"))
	srv.Set(`{"layoutId":"new","layouts":{"old":{"layout":"s","panes":[{"symbol":"P1","tf":"4h"}],"active":0,"opened":7},` +
		`"new":{"layout":"s","panes":[{"symbol":"GOLD"}],"active":0,"opened":9}}}`)
	s.RemoteChange(layoutsMade())
	settle(srv, c)
	if got := srv.Stored(); !strings.Contains(got, `"layoutId":"new"`) || !strings.Contains(got, `[{"symbol":"P1","tf":"4h"}]`) {
		t.Errorf("the server is %s", got)
	}
	same(t, "the page", view(s), srv.Stored())
	if len(*said) != 1 {
		t.Errorf("said %q", *said)
	}
}

// The page draws d1, and while that PATCH is under way draws d2 and leaves, which sends a second, and
// stays. The server takes both. Before the page's question about the two is answered, the desktop app
// erases d1. The page kept the layout from before both PATCHes among the copies that its own is an edit
// of, read "the server has no d1" as "I added d1", and sent d1 back. Both were taken, so the server has had
// d1: that it is gone is someone else's doing.
func TestADrawingErasedElsewhereAfterTwoPatchesStaysErased(t *testing.T) {
	// The second case is the drawing that only the second PATCH had: the layout of the first, which is
	// among the copies, never had it, and that must not make it one that the page added since.
	for erased, left := range map[string]string{"d1": "d2", "d2": "d1"} {
		s, srv, c, said := page(t, withLayouts)
		draw := func(id string) {
			s.Update("page", func(st *state.State) {
				a, _ := st.Layouts.Get("A")
				a.Panes[0].Drawings = append(a.Panes[0].Drawings, state.Drawing{ID: ptr(id)})
				st.Layouts.Set("A", a)
			})
		}
		draw("d1")
		c.Advance(400 * ms)
		draw("d2")
		if !s.Leave() {
			t.Fatal("both are small")
		}
		srv.Let(1)
		// The second arrives, and the desktop app erases a drawing before it is answered.
		srv.mu.Lock()
		for _, r := range srv.patches {
			if r.answered {
				continue
			}
			if err := srv.take(r); err != nil {
				t.Fatal(err)
			}
			srv.merge(`{"layouts":{"A":{"name":"a","layout":"s","panes":[{"symbol":"A1","drawings":[{"id":"` + left + `"}]}],"active":0}}}`)
			srv.release(r, nil)
		}
		srv.mu.Unlock()
		srv.tr.settle()
		s.RemoteChange(state.Change{Origin: "desktop", Keys: []string{"layouts", "panes"}, IDs: map[string][]string{"layouts": {"A"}}})
		settle(srv, c)
		if got := srv.Stored(); strings.Contains(got, `"`+erased+`"`) || !strings.Contains(got, `"`+left+`"`) {
			t.Errorf("%s erased: the server is %s\nthe PATCHes: %q", erased, got, srv.Patches())
		}
		same(t, "the page", view(s), srv.Stored())
		if len(*said) != 0 {
			t.Errorf("said %q", *said)
		}
	}
}

// The same two PATCHes, taken in their order, and the page's question about them fails. The desktop app
// erases d2, which only the second PATCH had, and the page's user renames the layout before the page has
// heard of anything. That PATCH goes with the layouts of both as the copies it is an edit of, and the first
// one's never had d2: the server read d2 as added since, and put it back. Both were taken, so the server
// has had every drawing of the second, and the copies say so.
func TestADrawingOfTheSecondOfTwoPatchesErasedElsewhere(t *testing.T) {
	s, srv, c, _ := page(t, withLayouts)
	draw := func(id string) {
		s.Update("page", func(st *state.State) {
			a, _ := st.Layouts.Get("A")
			a.Panes[0].Drawings = append(a.Panes[0].Drawings, state.Drawing{ID: ptr(id)})
			st.Layouts.Set("A", a)
		})
	}
	draw("d1")
	c.Advance(400 * ms)
	draw("d2")
	if !s.Leave() {
		t.Fatal("both are small")
	}
	srv.Hold(false, true)
	srv.Let(2)
	srv.AnswerState(errors.New("no server"))
	srv.Hold(false, false)
	srv.Set(`{"layouts":{"A":{"name":"a","layout":"s","panes":[{"symbol":"A1","drawings":[{"id":"d1"}]}],"active":0}}}`)
	retitle(s, "A", "renamed")
	c.Advance(400 * ms)
	settle(srv, c)
	if got := srv.Stored(); strings.Contains(got, `"d2"`) || !strings.Contains(got, `"name":"renamed","layout":"s","panes":[{"symbol":"A1","drawings":[{"id":"d1"}]}]`) {
		t.Errorf("the server is %s\nthe PATCHes: %q", got, srv.Patches())
	}
	s.Resync()
	settle(srv, c)
	same(t, "the page", view(s), srv.Stored())
}

// A PATCH with d1 fails, and nobody knows whether it arrived. The next one, with d1 and d2, is taken. The
// desktop app erases d2, and the page's user renames the layout before the page has heard of that. The
// layout went with the copies from before the first PATCH and of the first, neither of which had d2, so
// the server read d2 as added since and put it back. The server took the PATCH with d2: it has had d2.
func TestADrawingThatTheServerTookAfterAFailedPatchErasedElsewhere(t *testing.T) {
	for _, arrived := range []bool{false, true} {
		s, srv, c, _ := page(t, withLayouts)
		draw := func(id string) {
			s.Update("page", func(st *state.State) {
				a, _ := st.Layouts.Get("A")
				a.Panes[0].Drawings = append(a.Panes[0].Drawings, state.Drawing{ID: ptr(id)})
				st.Layouts.Set("A", a)
			})
		}
		draw("d1")
		c.Advance(400 * ms)
		draw("d2")
		if !s.Leave() {
			t.Fatal("both are small")
		}
		// The first fails while the second is under way, and the second is taken.
		if arrived {
			srv.Lose(1, errors.New("no answer"))
		} else {
			srv.Fail(1, errors.New("no answer"))
		}
		srv.Let(1)
		if got := srv.Stored(); !strings.Contains(got, `[{"id":"d1"},{"id":"d2"}]`) {
			t.Fatalf("the server took %s", got)
		}
		srv.Set(`{"layouts":{"A":{"name":"a","layout":"s","panes":[{"symbol":"A1","drawings":[{"id":"d1"}]}],"active":0}}}`)
		retitle(s, "A", "renamed")
		settle(srv, c)
		if got := srv.Stored(); strings.Contains(got, `"d2"`) || !strings.Contains(got, `"name":"renamed","layout":"s","panes":[{"symbol":"A1","drawings":[{"id":"d1"}]}]`) {
			t.Errorf("the first arrived: %v: the server is %s\nthe PATCHes: %q", arrived, got, srv.Patches())
		}
		s.Resync()
		settle(srv, c)
		same(t, "the page", view(s), srv.Stored())
	}
}

// What the page says of a layout that was deleted elsewhere. Opening B and going back to A is no edit of B
// that could be lost, and nothing is said when B is deleted. An edit of A that reached the server after A
// was deleted there was dropped by the server, with ok for an answer: the page says it when it learns that
// A is gone, as it does when it drops the edit itself. It names the layout, which isn't the one it shows.
func TestWhatIsSaidOfADeletedLayout(t *testing.T) {
	s, srv, c, said := page(t, withLayouts)
	s.Update("page", func(st *state.State) {
		b, _ := st.Layouts.Get("B")
		b.Opened = ptr(5.0)
		st.Layouts.Set("B", b)
		st.LayoutID = ptr("B")
	})
	s.Update("page", func(st *state.State) { st.LayoutID = ptr("A") })
	srv.Set(`{"layouts":{"B":null}}`)
	s.RemoteChange(layoutsMade("B"))
	settle(srv, c)
	if len(*said) != 0 || strings.Contains(srv.Stored(), `"B":`) {
		t.Errorf("after opening B and going back, B deleted elsewhere: said %q, the server is %s", *said, srv.Stored())
	}
	same(t, "the page", view(s), srv.Stored())

	const want = `The layout "mine" was deleted in another window, so the change to it wasn't saved.`
	for _, first := range []string{"the event", "the PATCH"} {
		s, srv, c, said = page(t, withLayouts)
		retitle(s, "A", "mine")
		srv.Set(`{"layoutId":"B","layouts":{"A":null}}`)
		if first == "the PATCH" {
			c.Advance(400 * ms)
			srv.Let(1)
		}
		s.RemoteChange(layoutsMade("A"))
		settle(srv, c)
		if len(*said) != 1 || (*said)[0] != want {
			t.Errorf("%s first: said %q", first, *said)
		} else if err := (layoutDeleted{"mine"}); !errors.Is(err, ErrLayoutDeleted) {
			t.Error("the error isn't ErrLayoutDeleted")
		}
		if strings.Contains(srv.Stored(), `"A":`) {
			t.Errorf("%s first: the server is %s", first, srv.Stored())
		}
		same(t, first+" first: the page", view(s), srv.Stored())
	}
}
