package remote

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/state"
)

// What web/js/persist.js didn't have: a state that didn't load, subscribers, and changes from elsewhere.

// ear collects what a subscriber is told.
type ear struct {
	s     *Store
	heard []state.Change
}

func hear(s *Store) *ear {
	e := &ear{s: s}
	s.Subscribe(func(c state.Change) { e.heard = append(e.heard, c) })
	return e
}

func heardIs(t *testing.T, e *ear, want ...state.Change) {
	t.Helper()
	e.s.track.(*track).settle()
	if !reflect.DeepEqual(e.heard, want) && (len(e.heard) > 0 || len(want) > 0) {
		t.Errorf("the subscriber heard %+v; want %+v", e.heard, want)
	}
}

func askedIs(t *testing.T, srv *fakeServer, want ...[]string) {
	t.Helper()
	if got := srv.Asked(); !reflect.DeepEqual(got, want) && (len(got) > 0 || len(want) > 0) {
		t.Errorf("the server was asked for %q; want %q", got, want)
	}
}

// The defaults that a page shows then must never replace what the server has.
func TestNothingIsSavedWhenTheStateDidntLoad(t *testing.T) {
	for name, breakIt := range map[string]func(*fakeServer){
		"no state":          func(f *fakeServer) { f.stateErr = errors.New("HTTP 500") },
		"no health":         func(f *fakeServer) { f.healthErr = errors.New("HTTP 500") },
		"a state of no use": func(f *fakeServer) { f.stateText = []byte("<html>") },
	} {
		srv, clock := newFakeServer(base), newClock()
		breakIt(srv)
		var said []string
		s := open(t, srv, clock, Options{OnError: func(err error) { said = append(said, err.Error()) }})
		if s.LoadErr() == nil {
			t.Fatalf("%s: no error", name)
		}
		if name != "a state of no use" && s.LoadErr().Error() != "HTTP 500" {
			t.Errorf("%s: %v", name, s.LoadErr())
		}
		if s.DataDir() != "" {
			t.Errorf("%s: the folder of a state that didn't load: %s", name, s.DataDir())
		}
		same(t, name+": the page", view(s), `{}`)
		srv.mu.Lock()
		srv.stateErr, srv.healthErr, srv.stateText = nil, nil, nil
		asked := len(srv.asked)
		srv.mu.Unlock()

		heard := hear(s)
		set(s, `{"layout":"2","watchlists":{"Main":["US:AAPL"]}}`)
		same(t, name+": the page", view(s), `{"layout":"2","watchlists":{"Main":["US:AAPL"]}}`)
		heardIs(t, heard, state.Change{Origin: "page", Keys: []string{"layout", "watchlists"}})
		clock.Advance(60 * sec)
		s.Save()
		s.Remote("desktop", []string{"layout"})
		s.Resync()
		s.Returned(time.Hour)
		if !s.Leave() {
			t.Errorf("%s: there is nothing that could get lost", name)
		}
		clock.Advance(60 * sec)
		sent(t, srv)
		srv.mu.Lock()
		if len(srv.asked) != asked {
			t.Errorf("%s: asked for the state again: %q", name, srv.asked[asked:])
		}
		srv.mu.Unlock()
		same(t, name+": the server", srv.Stored(), base)
		same(t, name+": the page", view(s), `{"layout":"2","watchlists":{"Main":["US:AAPL"]}}`)
		if len(said) != 0 {
			t.Errorf("%s: said %q", name, said)
		}
	}
}

func TestOpen(t *testing.T) {
	s, srv, _, _ := page(t, base)
	same(t, "the page", view(s), base)
	if s.DataDir() != "/d" {
		t.Errorf("the data folder is %q", s.DataDir())
	}
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if len(srv.asked) != 1 || srv.asked[0] != nil {
		t.Errorf("asked for %q", srv.asked)
	}
}

func TestSubscribersHearOwnEdits(t *testing.T) {
	s, _, _, _ := page(t, base)
	heard := hear(s)
	var second []state.Change
	cancel := s.Subscribe(func(c state.Change) {
		second = append(second, c)
		s.View(func(st *state.State) {}) // no lock is held
	})
	s.Update("desktop", func(st *state.State) { st.Layout = ptr("2") })
	heardIs(t, heard, state.Change{Origin: "desktop", Keys: []string{"layout"}})
	s.Update("desktop", func(st *state.State) { st.Layout = ptr("2") })
	heardIs(t, heard, state.Change{Origin: "desktop", Keys: []string{"layout"}})
	cancel()
	s.Update("other", func(st *state.State) {
		st.Drawings.Set("US:AAPL", []state.Drawing{{ID: ptr("b")}})
		st.Active = ptr(1)
	})
	heardIs(t, heard, state.Change{Origin: "desktop", Keys: []string{"layout"}}, state.Change{Origin: "other", Keys: []string{"active", "drawings"}})
	if len(second) != 1 {
		t.Errorf("after cancel: %+v", second)
	}
}

// A subscriber that changes the state hears its own change after the one it was told of.
func TestASubscriberThatChanges(t *testing.T) {
	s, _, _, _ := page(t, base)
	var heard []string
	s.Subscribe(func(c state.Change) {
		heard = append(heard, c.Origin)
		if c.Origin == "a" {
			s.Update("b", func(st *state.State) { st.Active = ptr(2) })
		}
	})
	s.Subscribe(func(c state.Change) { heard = append(heard, c.Origin+"'") })
	s.Update("a", func(st *state.State) { st.Active = ptr(1) })
	if want := []string{"a", "a'", "b", "b'"}; !slices.Equal(heard, want) {
		t.Errorf("%q", heard)
	}
}

func TestARemoteChangeIsPutIn(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	heard := hear(s)
	srv.Set(`{"watchlists":{"Main":["BINANCE:BTCUSDT","US:AAPL"]}}`)
	s.Remote("desktop", []string{"watchlists"})
	askedIs(t, srv, []string{"watchlists"})
	same(t, "the page", view(s), srv.Stored())
	heardIs(t, heard, state.Change{Origin: "desktop", Keys: []string{"watchlists"}})
	clock.Advance(60 * sec)
	sent(t, srv)
	if !s.Leave() {
		t.Error("nothing of the page's is unsent")
	}
	// An event for what the page has already is no change.
	s.Remote("http:other", []string{"watchlists", "layout", "nothing"})
	askedIs(t, srv, []string{"watchlists"}, []string{"layout", "nothing", "watchlists"})
	heardIs(t, heard, state.Change{Origin: "desktop", Keys: []string{"watchlists"}})
}

// A key that the server no longer has, and one whose value is null.
func TestARemoteChangeThatRemoves(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	heard := hear(s)
	srv.Drop("layout")
	srv.Set(`{"settings":null,"mine":{"a":1}}`)
	s.Remote("desktop", []string{"layout", "settings", "mine"})
	same(t, "the page", view(s), srv.Stored())
	heardIs(t, heard, state.Change{Origin: "desktop", Keys: []string{"layout", "mine", "settings"}})
	s.View(func(st *state.State) {
		if st.Layout != nil || st.Settings != nil {
			t.Errorf("layout %v, settings %v", st.Layout, st.Settings)
		}
	})
	clock.Advance(60 * sec)
	sent(t, srv)
}

func TestARemoteChangeUnderAnUnsentEdit(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	set(s, `{"layout":"2"}`)
	heard := hear(s)
	srv.Set(`{"layout":"3","active":1}`)
	s.Remote("desktop", []string{"layout", "active"})
	same(t, "the page", view(s), strings.Replace(base, `"layout":"1"`, `"layout":"2","active":1`, 1))
	heardIs(t, heard, state.Change{Origin: "desktop", Keys: []string{"active"}})
	clock.Advance(400 * ms)
	sent(t, srv, `{"layout":"2"}`)
	srv.Let(1)
	same(t, "the server", srv.Stored(), view(s)) // the later change won, and neither shows the loser
	clock.Advance(60 * sec)
	sent(t, srv, `{"layout":"2"}`)
}

// The page sets a key and sets it back before anything is sent, while someone else changed it. For the
// page nothing is different from what it loaded, but its value is the later one and has to win. A drawing
// that the page adds and takes away again is no edit of the other drawings of its symbol: what someone else
// added there meanwhile stays, and nothing is sent for the symbol.
func TestAnEditTakenBackUnderARemoteChange(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	set(s, `{"layout":"2","drawings":{"US:AAPL":[{"id":"mine"}]}}`)
	srv.Set(`{"layout":"3","drawings":{"US:AAPL":[{"id":"theirs"}]}}`)
	s.Remote("desktop", []string{"layout", "drawings"})
	same(t, "the page", view(s), strings.NewReplacer(`"layout":"1"`, `"layout":"2"`, `"US:AAPL":[]`, `"US:AAPL":[{"id":"theirs"},{"id":"mine"}]`).Replace(base))
	set(s, `{"layout":"1","drawings":{"US:AAPL":[{"id":"theirs"}]}}`)
	want := strings.Replace(base, `"US:AAPL":[]`, `"US:AAPL":[{"id":"theirs"}]`, 1)
	same(t, "the page", view(s), want)
	clock.Advance(400 * ms)
	sent(t, srv, `{"layout":"1"}`)
	srv.Let(1)
	same(t, "the server", srv.Stored(), want)
}

// The server already has what the page was about to send.
func TestARemoteChangeToThePagesOwnValue(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	set(s, `{"layout":"2"}`)
	srv.Set(`{"layout":"2"}`)
	s.Remote("desktop", []string{"layout"})
	clock.Advance(60 * sec)
	sent(t, srv)
	if !s.Leave() {
		t.Error("the server has it")
	}
}

func TestResyncAfterTheStreamReopens(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	set(s, `{"watchlists":{"Main":["US:AAPL"]}}`)
	heard := hear(s)
	// The server was started again, or the laptop slept: nothing was heard of these.
	srv.Set(`{"panes":[{"symbol":"US:AAPL","tf":"1h"}],"settings":{"theme":"light"},"watchlists":{"Theirs":[]},"new":[1]}`)
	srv.Drop("paper")
	s.Resync()
	askedIs(t, srv, nil)
	// The page's list is made again beside the one from elsewhere: it sends the lists it changed.
	want := `{"layout":"1","panes":[{"symbol":"US:AAPL","tf":"1h"}],"watchlists":{"Theirs":[],"Main":["US:AAPL"]},` +
		`"drawings":{"BINANCE:BTCUSDT":[{"id":"a","type":"hline","points":[{"time":1,"price":2}]}],"US:AAPL":[]},` +
		`"settings":{"theme":"light"},"new":[1]}`
	same(t, "the page", view(s), want)
	heardIs(t, heard, state.Change{Origin: OriginResync, Keys: []string{"new", "panes", "paper", "settings", "watchlists"}})
	clock.Advance(400 * ms)
	main := `{"listsChanged":{"watchlists":{"Main":{"to":["US:AAPL"]}}}}`
	sent(t, srv, main)
	srv.Let(1)
	same(t, "the server", srv.Stored(), want)
	clock.Advance(60 * sec)
	sent(t, srv, main)
	// A second one finds nothing new.
	s.Resync()
	heardIs(t, heard, state.Change{Origin: OriginResync, Keys: []string{"new", "panes", "paper", "settings", "watchlists"}})
	same(t, "the page", view(s), want)
}

func TestRemoteDrawingsGoBySymbol(t *testing.T) {
	stored := `{"drawings":{"BINANCE:BTCUSDT":[],"BINANCE:ETHUSDT":[],"US:AAPL":[{"id":"x"}],"US:MSFT":[{"id":"y"}]}}`
	s, srv, clock, _ := page(t, stored)
	set(s, `{"drawings":{"BINANCE:BTCUSDT":[{"id":"mine"}],"US:MSFT":null}}`)
	heard := hear(s)
	srv.Set(`{"drawings":{"BINANCE:ETHUSDT":[{"id":"theirs"}],"BINANCE:BTCUSDT":[{"id":"theirs too"}],"US:AAPL":null,"FX:EURUSD":[]}}`)
	s.Remote("desktop", []string{"drawings"})
	same(t, "the page", view(s), `{"drawings":{"BINANCE:BTCUSDT":[{"id":"theirs too"},{"id":"mine"}],"BINANCE:ETHUSDT":[{"id":"theirs"}],"FX:EURUSD":[]}}`)
	heardIs(t, heard, state.Change{Origin: "desktop", Keys: []string{"drawings"}})
	clock.Advance(400 * ms)
	sent(t, srv, `{"drawings":{"BINANCE:BTCUSDT":[{"id":"theirs too"},{"id":"mine"}],"US:MSFT":null}}`)
	srv.Let(1)
	same(t, "the server", srv.Stored(), view(s))
}

// Drawings that the server has as null, or not at all.
func TestRemoteDrawingsThatAreGone(t *testing.T) {
	for _, gone := range []func(*fakeServer){
		func(f *fakeServer) { f.Set(`{"drawings":null}`) },
		func(f *fakeServer) { f.Drop("drawings") },
	} {
		s, srv, clock, _ := page(t, base)
		gone(srv)
		s.Remote("desktop", []string{"drawings"})
		view(s)
		s.View(func(st *state.State) {
			if st.Drawings.Len() != 0 {
				t.Errorf("the page has drawings on %q", st.Drawings.Keys())
			}
		})
		set(s, `{"drawings":{"A":[]}}`)
		clock.Advance(400 * ms)
		sent(t, srv, `{"drawings":{"A":[]}}`)
		srv.Let(1)
		same(t, "the server", srv.Stored(), strings.Replace(base, base[strings.Index(base, `"drawings"`):strings.Index(base, `"settings"`)], `"drawings":{"A":[]},`, 1))
	}
}

func TestAFetchThatFailsChangesNothing(t *testing.T) {
	s, srv, clock, said := page(t, base)
	heard := hear(s)
	srv.Set(`{"layout":"3","active":2}`)
	srv.mu.Lock()
	srv.stateErr = errors.New("no server")
	srv.mu.Unlock()
	s.Remote("desktop", []string{"layout"})
	same(t, "the page", view(s), base)
	heardIs(t, heard)
	srv.mu.Lock()
	srv.stateErr = nil
	srv.mu.Unlock()
	s.Resync()
	same(t, "the page", view(s), srv.Stored())
	heardIs(t, heard, state.Change{Origin: OriginResync, Keys: []string{"active", "layout"}})
	if len(*said) != 0 {
		t.Errorf("said %q", *said)
	}
	clock.Advance(60 * sec)
	askedIs(t, srv, []string{"layout"}, nil)
}

// Without a new event or a Resync the store asks again by itself, further and further apart: until it has
// an answer the page may show what the server no longer has.
func TestAFetchThatFailsIsTriedAgain(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	heard := hear(s)
	srv.Set(`{"layout":"3","active":2}`)
	srv.mu.Lock()
	srv.stateErr = errors.New("no server")
	srv.mu.Unlock()
	s.Remote("desktop", []string{"layout"})
	for i, wait := range []time.Duration{5 * sec, 10 * sec, 20 * sec, 40 * sec, 60 * sec, 60 * sec} {
		clock.Advance(wait - ms)
		if got := len(srv.Asked()); got != i+1 {
			t.Fatalf("asked %d times before %v", got, wait)
		}
		clock.Advance(ms)
		if got := len(srv.Asked()); got != i+2 {
			t.Fatalf("asked %d times after %v", got, wait)
		}
	}
	// An event that comes in between is asked for at once, with what failed.
	s.Remote("http:other", []string{"active"})
	if got := srv.Asked(); len(got) != 8 || !slices.Equal(got[7], []string{"active", "layout"}) {
		t.Fatalf("asked for %q", got)
	}
	srv.mu.Lock()
	srv.stateErr = nil
	srv.mu.Unlock()
	clock.Advance(60 * sec)
	same(t, "the page", view(s), srv.Stored())
	heardIs(t, heard, state.Change{Origin: "desktop", Keys: []string{"layout"}}, state.Change{Origin: "http:other", Keys: []string{"active"}})
	n := len(srv.Asked())
	clock.Advance(10 * 60 * sec)
	if got := len(srv.Asked()); got != n {
		t.Errorf("asked again after an answer")
	}
}

// One request at a time, so that an older answer never comes after a newer one. What is heard of
// meanwhile is asked for after it.
func TestEventsDuringAFetch(t *testing.T) {
	s, srv, _, _ := page(t, base)
	heard := hear(s)
	srv.Hold(false, true)
	srv.Set(`{"layout":"2"}`)
	s.Remote("desktop", []string{"layout"})
	askedIs(t, srv, []string{"layout"})
	srv.Set(`{"layout":"3","active":1}`)
	s.Remote("http:a", []string{"layout"})
	s.Remote("http:b", []string{"active"})
	askedIs(t, srv, []string{"layout"})
	srv.AnswerState(nil)
	same(t, "the page", view(s), strings.Replace(base, `"layout":"1"`, `"layout":"2"`, 1))
	askedIs(t, srv, []string{"layout"}, []string{"active", "layout"})
	srv.AnswerState(nil)
	same(t, "the page", view(s), srv.Stored())
	heardIs(t, heard,
		state.Change{Origin: "desktop", Keys: []string{"layout"}},
		state.Change{Origin: "http:a", Keys: []string{"layout"}},
		state.Change{Origin: "http:b", Keys: []string{"active"}})
}

// The server writes a PATCH to the file before it has it in memory. Meanwhile it answers with the state
// from before: an answer that was asked for during a PATCH of the same key says nothing about which of the
// two the server has in the end.
func TestARemoteChangeDuringAPatch(t *testing.T) {
	for _, order := range []string{"the answer to the GET first", "the answer to the PATCH first"} {
		for _, patch := range []string{"arrives", "fails", "is lost"} {
			name := order + ", the PATCH " + patch
			s, srv, clock, _ := page(t, base)
			heard := hear(s)
			set(s, `{"layout":"2"}`)
			clock.Advance(400 * ms) // the PATCH is under way
			heard.heard = nil
			srv.Set(`{"layout":"3","active":1}`) // the desktop app, while the server writes the PATCH
			srv.Hold(false, order == "the answer to the PATCH first")
			s.Remote("desktop", []string{"layout", "active"})
			answer := func() {
				switch patch {
				case "arrives":
					srv.Let(1)
				case "fails":
					srv.Fail(1, errors.New("no server"))
				case "is lost":
					srv.Lose(1, errors.New("no answer"))
				}
			}
			if order == "the answer to the GET first" {
				// active is taken, layout isn't.
				same(t, name+": the page", view(s), strings.Replace(base, `"layout":"1"`, `"layout":"2","active":1`, 1))
				answer()
			} else {
				answer()
				srv.AnswerState(nil) // layout "3", from before the PATCH
				same(t, name+": the page", view(s), strings.Replace(base, `"layout":"1"`, `"layout":"2","active":1`, 1))
				if patch == "arrives" {
					srv.AnswerState(nil) // the second GET, for layout alone
				}
				srv.Hold(false, false)
			}
			heardIs(t, heard, state.Change{Origin: "desktop", Keys: []string{"active"}})
			clock.Advance(60 * sec)
			// After a PATCH without an answer the layout is asked for once more, when the page has asked
			// what became of the PATCH.
			switch {
			case patch == "arrives" || order == "the answer to the PATCH first":
				askedIs(t, srv, []string{"active", "layout"}, []string{"layout"})
			default:
				askedIs(t, srv, []string{"active", "layout"}, []string{"layout"}, []string{"layout"})
			}
			if patch != "fails" {
				sent(t, srv, `{"layout":"2"}`) // also after a lost answer: the page asked, and the server had it
			} else {
				sent(t, srv, `{"layout":"2"}`, `{"layout":"2"}`)
				srv.Let(1)
			}
			same(t, name+": the page", view(s), strings.Replace(base, `"layout":"1"`, `"layout":"2","active":1`, 1))
			same(t, name+": the server", srv.Stored(), view(s))
			if !s.Leave() {
				t.Errorf("%s: something is unsent", name)
			}
		}
	}
}

// The other way round: the desktop app's change comes after the server has taken the PATCH, and the page
// hears of it while the PATCH still waits for its answer.
func TestARemoteChangeAfterAPatchThatIsUnderWay(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	heard := hear(s)
	set(s, `{"layout":"2","drawings":{"US:AAPL":[{"id":"mine"}]}}`)
	clock.Advance(400 * ms)
	heard.heard = nil
	srv.Reach() // the server has the PATCH
	srv.Set(`{"layout":"3","drawings":{"US:AAPL":[{"id":"theirs"}],"FX:EURUSD":[]}}`)
	s.Remote("desktop", []string{"layout", "drawings"})
	same(t, "the page", view(s), strings.NewReplacer(`"layout":"1"`, `"layout":"2"`, `"US:AAPL":[]`, `"US:AAPL":[{"id":"mine"}],"FX:EURUSD":[]`).Replace(base))
	heardIs(t, heard, state.Change{Origin: "desktop", Keys: []string{"drawings"}})
	srv.Let(1) // the answer: the server had it already
	same(t, "the page", view(s), srv.Stored())
	heardIs(t, heard, state.Change{Origin: "desktop", Keys: []string{"drawings"}}, state.Change{Origin: "desktop", Keys: []string{"drawings", "layout"}})
	clock.Advance(60 * sec)
	if got := srv.Patches(); len(got) != 1 {
		t.Errorf("%d PATCHes", len(got))
	}
}

// A PATCH's answer and its own event come in either order. Task W4 skips the page's own events; one
// that reaches the store all the same costs a request and changes nothing.
func TestThePatchsAnswerAndItsEvent(t *testing.T) {
	for _, first := range []string{"the event", "the answer"} {
		s, srv, clock, _ := page(t, base)
		set(s, `{"layout":"2","drawings":{"US:AAPL":[{"id":"b"}]}}`)
		heard := hear(s)
		clock.Advance(400 * ms)
		want := strings.NewReplacer(`"layout":"1"`, `"layout":"2"`, `"US:AAPL":[]`, `"US:AAPL":[{"id":"b"}]`).Replace(base)
		if first == "the event" {
			srv.Set(srv.Patches()[0]) // the server has it and says so
			s.Remote("http:me", []string{"drawings", "layout"})
			same(t, "the page", view(s), want)
			srv.Fail(1, nil) // only the answer is left
		} else {
			srv.Let(1)
			s.Remote("http:me", []string{"drawings", "layout"})
		}
		same(t, first+" first: the page", view(s), want)
		same(t, first+" first: the server", srv.Stored(), want)
		heardIs(t, heard)
		clock.Advance(60 * sec)
		if got := srv.Patches(); len(got) != 1 {
			t.Errorf("%s first: %d PATCHes", first, len(got))
		}
		if !s.Leave() {
			t.Errorf("%s first: something is unsent", first)
		}
	}
}

// The server ends a stream that fell 256 events behind, and a stream can die while the machine sleeps. In
// both cases events were missed, of which the page knows neither the keys nor the origins.
func TestResyncFindsWhatWasMissed(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	heard := hear(s)
	set(s, `{"layout":"2"}`)
	clock.Advance(400 * ms) // a PATCH is under way when the stream comes back
	heard.heard = nil
	srv.Reach()
	srv.Set(`{"layout":"3","active":4,"drawings":{"US:AAPL":[{"id":"x"}],"BINANCE:BTCUSDT":null}}`)
	srv.Drop("paper")
	s.Returned(StaleAfter - ms)
	askedIs(t, srv)
	s.Returned(StaleAfter)
	askedIs(t, srv, nil)
	heardIs(t, heard, state.Change{Origin: OriginResync, Keys: []string{"active", "drawings", "paper"}})
	srv.Let(1)
	askedIs(t, srv, nil, []string{"layout"})
	same(t, "the page", view(s), srv.Stored())
	heardIs(t, heard, state.Change{Origin: OriginResync, Keys: []string{"active", "drawings", "paper"}}, state.Change{Origin: OriginResync, Keys: []string{"layout"}})
	clock.Advance(60 * sec)
	if got := srv.Patches(); len(got) != 1 {
		t.Errorf("%d PATCHes", len(got))
	}
}

// TradeCraft was started again with another data folder while the page was open. Its state isn't this
// page's: nothing of it is taken in, and nothing of the page's goes there.
func TestResyncWithAnotherServer(t *testing.T) {
	for _, tc := range []struct {
		health Health
		says   string
	}{
		{Health{DataDirID: "e1", DataDir: "/e", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true, StateChanges: true, PatchNumbers: true}, "TradeCraft now uses another data folder, /e. Reload the page to see it"},
		{Health{DataDir: "/d"}, "an earlier version of TradeCraft is running, which can't save from this page. Start the newer one again, or reload the page without these changes"},
	} {
		s, srv, clock, said := page(t, base)
		heard := hear(s)
		srv.mu.Lock()
		srv.health = tc.health
		srv.mu.Unlock()
		srv.Set(`{"layout":"9","watchlists":{"Other":[]}}`)
		s.Resync()
		same(t, "the page", view(s), base)
		if !slices.Equal(*said, []string{tc.says}) {
			t.Errorf("said %q", *said)
		}
		// The stream's events are about the other state from here on.
		s.Remote("desktop", []string{"layout"})
		same(t, "the page", view(s), base)
		heardIs(t, heard)
		askedIs(t, srv)
		clock.Advance(10 * 60 * sec)
		askedIs(t, srv)
		// The first one is back.
		srv.mu.Lock()
		srv.health = Health{DataDirID: "d1", DataDir: "/d", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true, StateChanges: true, PatchNumbers: true}
		srv.mu.Unlock()
		s.Resync()
		askedIs(t, srv, nil)
		same(t, "the page", view(s), srv.Stored())
		srv.Set(`{"layout":"10"}`)
		s.Remote("desktop", []string{"layout"})
		same(t, "the page", view(s), srv.Stored())
		askedIs(t, srv, nil, []string{"layout"})
		if len(*said) != 1 {
			t.Errorf("said %q", *said)
		}
	}
}

// A mistake in the caller's code: the state would never encode again. The edit is undone and said.
func TestUpdateWithBrokenRawJSON(t *testing.T) {
	s, srv, clock, said := page(t, base)
	heard := hear(s)
	s.Update("page", func(st *state.State) {
		st.Layout = ptr("2")
		st.Paper = json.RawMessage(`{"cash":`)
	})
	same(t, "the page", view(s), base)
	heardIs(t, heard)
	if len(*said) != 1 || !strings.HasPrefix((*said)[0], "a change can't be saved and is undone: paper: ") {
		t.Errorf("said %q", *said)
	}
	clock.Advance(60 * sec)
	sent(t, srv)
	set(s, `{"layout":"2"}`)
	clock.Advance(400 * ms)
	sent(t, srv, `{"layout":"2"}`)
}

// Update returns while the server doesn't answer anything.
func TestUpdateDoesntWait(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	srv.Hold(true, true)
	set(s, `{"layout":"2"}`)
	clock.Advance(400 * ms) // the save asks, and gets no answer
	s.Resync()              // so does this
	set(s, `{"layout":"3"}`)
	s.Save()
	s.Remote("desktop", []string{"active"})
	same(t, "the page", view(s), strings.Replace(base, `"layout":"1"`, `"layout":"3"`, 1))
	if !s.Leave() { // sends it all the same
		t.Error("a small PATCH with keepalive arrives")
	}
	sent(t, srv, `{"layout":"3"}`)
}

// Pages, the desktop app and the stream's events at the same time, for the race detector. In the end
// every page shows what the server has.
func TestManyAtOnce(t *testing.T) {
	srv, clock := newFakeServer(base), newClock()
	srv.auto = true
	pages := []*Store{open(t, srv, clock, Options{}), open(t, srv, clock, Options{}), open(t, srv, clock, Options{})}
	for _, s := range pages {
		s.Subscribe(func(c state.Change) { s.View(func(*state.State) {}) })
	}
	var wg sync.WaitGroup
	for i, s := range pages {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := range 40 {
				switch n % 4 {
				case 0:
					set(s, fmt.Sprintf(`{"layout":"%d-%d"}`, i, n))
				case 1:
					set(s, fmt.Sprintf(`{"drawings":{"S%d":[{"id":"%d"}]}}`, i, n))
				case 2:
					set(s, fmt.Sprintf(`{"mine%d":%d,"drawings":{"shared":[{"id":"%d-%d"}]}}`, i, n, i, n))
				case 3:
					s.Leave()
					s.Save()
				}
				for _, other := range pages {
					other.Remote("http", []string{"layout", "drawings"})
				}
				if n%10 == 9 {
					s.Resync()
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for n := range 40 {
			srv.Set(fmt.Sprintf(`{"active":%d,"drawings":{"D":[{"id":"%d"}]}}`, n, n))
			for _, s := range pages {
				s.Remote("desktop", []string{"active", "drawings"})
			}
		}
	}()
	wg.Wait()
	// What is left to send goes, and after one more look every page has the server's state.
	for range 3 {
		clock.Advance(10 * 60 * sec)
	}
	for _, s := range pages {
		s.Resync()
	}
	want := srv.Stored()
	for i, s := range pages {
		same(t, fmt.Sprintf("page %d", i), view(s), want)
		if !s.Leave() {
			t.Errorf("page %d has something unsent", i)
		}
	}
	if got := srv.Stored(); got != want {
		t.Errorf("a page sent something after its look:\n%s\n%s", want, got)
	}
}

// The store knows that the server has another data folder, and the user was told to reload. An edit just
// before that reload must not go there with the page: Leave asks first, as a save does, and says that the
// edit can get lost.
func TestLeavingAServerWithAnotherFolder(t *testing.T) {
	for _, found := range []string{"by a Resync", "by a save"} {
		s, srv, clock, said := page(t, base)
		srv.mu.Lock()
		srv.health = Health{DataDirID: "e1", DataDir: "/e", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true, StateChanges: true, PatchNumbers: true}
		srv.mu.Unlock()
		lists := `"listsChanged":{"watchlists":{"Mine":{"to":["US:AAPL"]},"Main":null}}`
		want := `{` + lists + `}`
		if found == "by a Resync" {
			s.Resync()
			view(s)
			if !s.Leave() {
				t.Errorf("%s: a page without edits can go", found)
			}
		} else {
			set(s, `{"layout":"2"}`)
			clock.Advance(400 * ms)
			want = `{"layout":"2",` + lists + `}`
		}
		if len(*said) != 1 {
			t.Fatalf("%s: said %q", found, *said)
		}
		set(s, `{"watchlists":{"Mine":["US:AAPL"]}}`)
		if s.Leave() {
			t.Errorf("%s: the edit has nowhere to go", found)
		}
		sent(t, srv)
		same(t, found+": the other folder", srv.Stored(), base)
		if s.Leave() {
			t.Errorf("%s: the second time", found)
		}
		sent(t, srv)
		// The first folder is back.
		srv.mu.Lock()
		srv.health = Health{DataDirID: "d1", DataDir: "/d", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true, StateChanges: true, PatchNumbers: true}
		srv.mu.Unlock()
		s.Resync()
		clock.Advance(60 * sec)
		sent(t, srv, want)
		srv.Let(1)
		if !s.Leave() {
			t.Errorf("%s: it is saved", found)
		}
		same(t, found+": the page", view(s), srv.Stored())
	}
}

// TradeCraft stops while the page asks for an event's keys, and another folder's server has the port
// before the stream is open again. The next try must not take that server's lists for the page's.
func TestAFetchIsTriedAgainOnAnotherServer(t *testing.T) {
	s, srv, clock, said := page(t, base)
	heard := hear(s)
	srv.mu.Lock()
	srv.stateErr = errors.New("no server")
	srv.mu.Unlock()
	s.Remote("desktop", []string{"watchlists"})
	view(s)
	srv.Set(`{"watchlists":{"Other":["US:MSFT"]}}`)
	srv.mu.Lock()
	srv.stateErr, srv.health = nil, Health{DataDirID: "e1", DataDir: "/e", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true, StateChanges: true, PatchNumbers: true}
	srv.mu.Unlock()
	clock.Advance(5 * sec)
	same(t, "the page", view(s), base)
	heardIs(t, heard)
	askedIs(t, srv, []string{"watchlists"})
	if !slices.Equal(*said, []string{"TradeCraft now uses another data folder, /e. Reload the page to see it"}) {
		t.Errorf("said %q", *said)
	}
	// A try after a failure on the page's own server asks who is there, and then for the keys.
	srv.mu.Lock()
	srv.stateErr, srv.health = errors.New("no server"), Health{DataDirID: "d1", DataDir: "/d", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true, StateChanges: true, PatchNumbers: true}
	srv.mu.Unlock()
	s.Resync()
	view(s)
	srv.mu.Lock()
	srv.stateErr = nil
	srv.mu.Unlock()
	clock.Advance(60 * sec)
	same(t, "the page", view(s), srv.Stored())
	if len(*said) != 1 {
		t.Errorf("said %q", *said)
	}
}

// OnError is called without the store's lock. A Resync that comes meanwhile isn't lost.
func TestAResyncWhileOnErrorRuns(t *testing.T) {
	srv, clock := newFakeServer(base), newClock()
	var s *Store
	said := 0
	s = open(t, srv, clock, Options{OnError: func(error) {
		said++
		srv.mu.Lock()
		srv.health = Health{DataDirID: "d1", DataDir: "/d", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true, StateChanges: true, PatchNumbers: true}
		srv.mu.Unlock()
		s.Remote("desktop", []string{"layout"}) // of the stream that is going away: not asked for
		s.Resync()                              // the stream to the page's own server opened
	}})
	srv.mu.Lock()
	srv.health = Health{DataDirID: "e1", DataDir: "/e", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true, StateChanges: true, PatchNumbers: true}
	srv.mu.Unlock()
	srv.Set(`{"layout":"7"}`)
	s.Resync()
	same(t, "the page", view(s), srv.Stored())
	askedIs(t, srv, nil)
	if said != 1 {
		t.Errorf("said %d times", said)
	}
	clock.Advance(10 * 60 * sec)
	askedIs(t, srv, nil)
}

// A file from elsewhere has values that don't fit their types, which the state keeps. Once the page has
// put a fitting value in their place they are gone, also when that value is deleted afterwards.
func TestAnOddValueDoesntComeBack(t *testing.T) {
	s, srv, clock, _ := page(t, `{"layout":5,"drawings":{"A":{"old":1},"B":[]},"watchlists":{"Main":7,"Other":[]}}`)
	s.Update("page", func(st *state.State) {
		st.Layout = ptr("2")
		st.Drawings.Set("A", []state.Drawing{{ID: ptr("a")}})
		st.Watchlists.Set("Main", []string{"US:AAPL"})
	})
	clock.Advance(400 * ms)
	sent(t, srv, `{"layout":"2","drawings":{"A":[{"id":"a"}]},"listsChanged":{"watchlists":{"Main":{"from":7,"to":["US:AAPL"]}}}}`)
	srv.Let(1)
	s.Update("page", func(st *state.State) {
		st.Layout = nil
		st.Drawings.Delete("A")
		st.Watchlists.Delete("Main")
	})
	clock.Advance(400 * ms)
	if got := srv.Patches(); len(got) != 2 || got[1] != `{"layout":null,"drawings":{"A":null},"listsChanged":{"watchlists":{"Main":null}}}` {
		t.Fatalf("PATCHes %q", got)
	}
	srv.Let(1)
	same(t, "the page", view(s), `{"drawings":{"B":[]},"watchlists":{"Other":[]}}`)
	same(t, "the server", srv.Stored(), `{"layout":null,"drawings":{"B":[]},"watchlists":{"Other":[]}}`)
}

// OnError hears two kinds of error, and the page words them differently: a save that failed and is tried
// again, also because the server is another one, and a Resync that found another server with nothing to
// save.
func TestOnErrorSaysWhenTheServerIsAnother(t *testing.T) {
	other := Health{DataDirID: "e1", DataDir: "/e", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true, StateChanges: true, PatchNumbers: true}
	const says = "TradeCraft now uses another data folder, /e. Reload the page to see it"
	for _, found := range []string{"by a Resync, with nothing to save", "by a save"} {
		var got []error
		srv, clock := newFakeServer(base), newClock()
		s := open(t, srv, clock, Options{OnError: func(err error) { got = append(got, err) }})
		srv.mu.Lock()
		srv.health = other
		srv.mu.Unlock()
		if found == "by a save" {
			set(s, `{"layout":"2v"}`)
			clock.Advance(400 * ms)
		} else {
			s.Resync()
		}
		view(s) // waits for the store's goroutines
		if len(got) != 1 || OtherServer(got[0]) != (found != "by a save") || got[0].Error() != says {
			t.Errorf("found %s: %v", found, got)
		}
		if found != "by a save" {
			continue
		}
		// The page's own server is back: the edit arrives.
		srv.mu.Lock()
		srv.health = Health{DataDirID: "d1", DataDir: "/d", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true, StateChanges: true, PatchNumbers: true}
		srv.mu.Unlock()
		clock.Advance(5 * sec)
		sent(t, srv, `{"layout":"2v"}`)
		srv.Let(1)
	}
	if OtherServer(errors.New("Failed to fetch")) || OtherServer(nil) {
		t.Error("an error of the network counts as another server")
	}
}

// The page has an unsent edit of one drawing when the desktop app adds another to the same symbol, edits a
// third and removes a fourth. The page's list is one symbol's part, but its PATCH must not take back what
// the app did to the other drawings: the page merges the two lists by id, and sends the result.
func TestAnUnsentEditOfOneDrawingKeepsTheOthersFromElsewhere(t *testing.T) {
	d := func(id string, price int, more string) string {
		return fmt.Sprintf(`{"id":%q,"type":"hline","points":[{"time":1,"price":%d}]%s}`, id, price, more)
	}
	stored := `{"drawings":{"S":[` + d("a", 1, "") + `,` + d("b", 1, "") + `,` + d("c", 1, "") + `,` + d("gone", 1, "") + `]}}`
	s, srv, clock, _ := page(t, stored)
	// The page moves a, removes c and adds mine.
	set(s, `{"drawings":{"S":[`+d("a", 5, "")+`,`+d("b", 1, "")+`,`+d("gone", 1, "")+`,`+d("mine", 1, "")+`]}}`)
	heard := hear(s)
	// The app gives a a colour, moves b, removes gone and adds theirs.
	srv.Set(`{"drawings":{"S":[` + d("a", 1, `,"color":"#f00","zz":1.50`) + `,` + d("b", 7, "") + `,` + d("c", 1, "") + `,` + d("theirs", 1, "") + `]}}`)
	s.Remote("desktop", []string{"drawings"})
	want := `{"drawings":{"S":[` + d("a", 5, `,"color":"#f00","zz":1.50`) + `,` + d("b", 7, "") + `,` + d("theirs", 1, "") + `,` + d("mine", 1, "") + `]}}`
	same(t, "the page", view(s), want)
	heardIs(t, heard, state.Change{Origin: "desktop", Keys: []string{"drawings"}})
	clock.Advance(400 * ms)
	sent(t, srv, want)
	srv.Let(1)
	same(t, "the server", srv.Stored(), want)
	if !strings.Contains(srv.Stored(), `"zz":1.50`) {
		t.Errorf("the key from elsewhere isn't as it was: %s", srv.Stored())
	}
	clock.Advance(60 * sec)
	sent(t, srv, want)
	if !s.Leave() {
		t.Error("the server has it all")
	}
}

// The first drawing of a symbol, made in the page and in the app at the same time: both stay.
func TestTwoFirstDrawingsOfASymbol(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	set(s, `{"drawings":{"FX:EURUSD":[{"id":"mine"}]}}`)
	srv.Set(`{"drawings":{"FX:EURUSD":[{"id":"theirs"}]}}`)
	s.Remote("desktop", []string{"drawings"})
	clock.Advance(400 * ms)
	sent(t, srv, `{"drawings":{"FX:EURUSD":[{"id":"theirs"},{"id":"mine"}]}}`)
	srv.Let(1)
	same(t, "the server", srv.Stored(), view(s))
}

// The page's PATCH of [a, mine] fails, and before it is tried again the desktop app adds theirs. Nobody
// knows what the server has of the page's list then, so the page sends it again whatever comes; what it
// sends is still the server's list with the page's own change, measured from what the server had before the
// PATCH that failed. When that comes out as the very list the server has, there is nothing of the page's
// left to send, and the page knows again what the server has.
func TestAFailedSaveStillMergesWhatCameMeanwhile(t *testing.T) {
	for name, reaches := range map[string]bool{"the PATCH never arrived": false, "only its answer was lost": true} {
		s, srv, clock, _ := page(t, `{"drawings":{"S":[{"id":"a"}]}}`)
		set(s, `{"drawings":{"S":[{"id":"a"},{"id":"mine"}]}}`)
		clock.Advance(400 * ms)
		if reaches {
			srv.Lose(1, errors.New("no answer"))
			srv.Set(`{"drawings":{"S":[{"id":"a"},{"id":"mine"},{"id":"theirs"}]}}`)
		} else {
			srv.Fail(1, errors.New("no server"))
			srv.Set(`{"drawings":{"S":[{"id":"a"},{"id":"theirs"}]}}`)
		}
		s.Remote("desktop", []string{"drawings"})
		clock.Advance(5 * sec)
		patches := 4
		if reaches {
			patches = 3 // the server's list has the page's drawing already
		} else {
			srv.Let(1)
		}
		for _, id := range []string{"a", "mine", "theirs"} {
			if n := strings.Count(srv.Stored(), `"`+id+`"`); n != 1 {
				t.Errorf("%s: the server has %s %d times: %s", name, id, n, srv.Stored())
			}
		}
		same(t, name+": the page", view(s), srv.Stored())
		// A second failure, after a merge: the base is what the server had at that merge.
		set(s, `{"drawings":{"S":[{"id":"mine"},{"id":"theirs"},{"id":"more"}]}}`) // a goes, more comes
		clock.Advance(400 * ms)
		srv.Fail(1, errors.New("no server"))
		srv.Set(`{"drawings":{"S":[{"id":"a"},{"id":"mine"},{"id":"t2"}]}}`) // theirs goes, t2 comes
		s.Remote("desktop", []string{"drawings"})
		clock.Advance(60 * sec)
		srv.Let(1)
		same(t, name+": the server", srv.Stored(), `{"drawings":{"S":[{"id":"mine"},{"id":"t2"},{"id":"more"}]}}`)
		same(t, name+": the page", view(s), srv.Stored())
		clock.Advance(60 * sec)
		if got := srv.Patches(); len(got) != patches {
			t.Errorf("%s: %d PATCHes: %q", name, len(got), got)
		}
		if !s.Leave() {
			t.Errorf("%s: the server has it all", name)
		}
	}
}
