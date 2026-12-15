package server_test

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"tradecraft/internal/state"
)

const (
	layoutA = `{"name":"a","layout":"s","panes":[{"symbol":"A1"}],"active":0}`
	layoutB = `{"name":"b","layout":"2h","panes":[{"symbol":"B1"},{"symbol":"B2"}],"active":1}`
)

// withLayouts gives the server the layouts A, which is open, and B.
func withLayouts(t *testing.T, srv *httptest.Server) {
	t.Helper()
	patch(t, srv, `{"watchlists":{"Main":["X"]},"layoutId":"A","layouts":{"A":`+layoutA+`,"B":`+layoutB+`}}`)
}

func stateIs(t *testing.T, srv *httptest.Server, path, want string) {
	t.Helper()
	got := ask(t, srv, "GET", path, "", 200)
	if same, err := state.SameJSON(got, []byte(want)); err != nil || !same {
		t.Errorf("GET %s is %s; want %s (%v)", path, got, want, err)
	}
}

func TestPatchMergesLayouts(t *testing.T) {
	srv, _ := newTestServer(t)
	withLayouts(t, srv)
	// The mirror of the open layout came with them.
	stateIs(t, srv, "/api/state?keys=layout,panes,active,settings",
		`{"layout":"1","panes":[{"symbol":"A1"}],"active":0,"settings":{"syncCrosshair":true,"syncSymbol":false}}`)
	// One layout is replaced, one removed and one added. The others stay.
	patch(t, srv, `{"layouts":{"A":{"name":"changed"},"C":{"name":"c"}}}`)
	stateIs(t, srv, "/api/state?keys=layouts", `{"layouts":{"A":{"name":"changed"},"B":`+layoutB+`,"C":{"name":"c"}}}`)
	patch(t, srv, `{"layouts":{"B":null}}`)
	stateIs(t, srv, "/api/state?keys=layouts", `{"layouts":{"A":{"name":"changed"},"C":{"name":"c"}}}`)
	// The open layout has no charts now, and neither has the mirror.
	stateIs(t, srv, "/api/state?keys=layout,panes,active", `{}`)
	var h struct{ LayoutsByID bool }
	if json.Unmarshal(ask(t, srv, "GET", "/api/health", "", 200), &h) != nil || !h.LayoutsByID {
		t.Error("the health doesn't say that layouts are merged by id")
	}
}

// The documentation says to send a chart's layout under "layouts". The first such PATCH to a state from
// before layouts keeps the charts that the top-level keys had: they are a layout, and still what is shown.
func TestTheFirstLayoutsPatchKeepsTheCharts(t *testing.T) {
	srv, st := newTestServer(t)
	patch(t, srv, `{"layout":"4","panes":[{"symbol":"P1"},{"symbol":"P2"}],"active":1}`)
	patch(t, srv, `{"layouts":{"X":{"name":"x"}}}`)
	stateIs(t, srv, "/api/state?keys=layout,panes,active", `{"layout":"4","panes":[{"symbol":"P1"},{"symbol":"P2"}],"active":1}`)
	var got struct {
		LayoutID string
		Layouts  map[string]struct {
			Layout string
			Panes  []struct{ Symbol string }
			Active int
		}
	}
	if err := json.Unmarshal(st.Raw(), &got); err != nil {
		t.Fatal(err)
	}
	l, ok := got.Layouts[got.LayoutID]
	if !ok || got.LayoutID == "X" || len(got.Layouts) != 2 || l.Layout != "4" || len(l.Panes) != 2 || l.Panes[1].Symbol != "P2" || l.Active != 1 {
		t.Errorf("the state is %s", st.Raw())
	}
}

func TestAStalePatchIs409(t *testing.T) {
	srv, st := newTestServer(t)
	// Without layouts a patch of the charts is taken as ever. With the header it is from a tab that loaded a
	// layout, which is gone with all the others: the charts that stayed aren't that tab's.
	patch(t, srv, `{"panes":[{"symbol":"old"}]}`)
	ask(t, srv, "PATCH", "/api/state", `{"panes":[{"symbol":"older"}]}`, 409, "X-TradeCraft-Layout", "A")
	withLayouts(t, srv)
	before := string(st.Raw())
	ev := events(t, srv, "tab1")

	// A browser tab from before the layouts sends no header.
	b := ask(t, srv, "PATCH", "/api/state", `{"panes":[{"symbol":"Z"}],"watchlists":{}}`, 409)
	var refusal struct {
		Error       string
		StaleLayout bool
	}
	if json.Unmarshal(b, &refusal) != nil || !refusal.StaleLayout || !strings.Contains(refusal.Error, "reload") {
		t.Errorf("the refusal is %s", b)
	}
	ask(t, srv, "PUT", "/api/state", `{"layout":"4"}`, 409)
	ask(t, srv, "PATCH", "/api/state", `{"active":1}`, 409, "X-TradeCraft-Layout", "gone")
	ask(t, srv, "PATCH", "/api/state?drawingsRev=x", `{"active":1}`, 409)
	if got := string(st.Raw()); got != before {
		t.Errorf("a refused patch changed the state: %s", got)
	}

	// With the header the charts go into the sender's layout, whichever is open.
	st.Update("desktop", func(s *state.State) { id := "B"; s.LayoutID = &id })
	if e := next(t, ev); e.Data != `{"origin":"desktop","keys":["active","layout","layoutId","panes"]}` {
		t.Fatalf("%+v", e)
	}
	patch(t, srv, `{"panes":[{"symbol":"A1","tf":"1h"}],"layout":"2v"}`, "X-TradeCraft-Layout", "A", "x-tc-client", "tab1")
	if e := next(t, ev); e.Data != `{"origin":"http:tab1","keys":["layouts"],"ids":{"layouts":["A"]}}` {
		t.Fatalf("%+v", e)
	}
	var got struct {
		Layouts map[string]struct {
			Layout string
			Panes  json.RawMessage
		}
		Panes json.RawMessage
	}
	if err := json.Unmarshal(ask(t, srv, "GET", "/api/state", "", 200), &got); err != nil {
		t.Fatal(err)
	}
	if a := got.Layouts["A"]; a.Layout != "2h" || string(a.Panes) != `[{"symbol":"A1","tf":"1h"}]` {
		t.Errorf("A is %+v", a)
	}
	if b := got.Layouts["B"]; string(b.Panes) != `[{"symbol":"B1"},{"symbol":"B2"}]` || string(got.Panes) != string(b.Panes) {
		t.Errorf("B is %+v and the mirror's panes are %s", b, got.Panes)
	}

	// An id that a header can't hold as it is comes escaped.
	patch(t, srv, `{"layouts":{"é, ü":{"name":"odd"}}}`)
	next(t, ev)
	patch(t, srv, `{"panes":[{"symbol":"E"}]}`, "X-TradeCraft-Layout", "%C3%A9%2C%20%C3%BC")
	if e := next(t, ev); e.Data != `{"origin":"http","keys":["layouts"],"ids":{"layouts":["é, ü"]}}` {
		t.Fatalf("%+v", e)
	}
}

func TestTheEventCarriesIds(t *testing.T) {
	srv, st := newTestServer(t)
	ev := events(t, srv)
	withLayouts(t, srv)
	if e := next(t, ev); e.Data != `{"origin":"http","keys":["active","layout","layoutId","layouts","panes","settings","watchlists"],"ids":{"layouts":["A","B"]}}` {
		t.Fatalf("%+v", e)
	}
	patch(t, srv, `{"layouts":{"B":null,"C":{"name":"c"}}}`)
	if e := next(t, ev); e.Data != `{"origin":"http","keys":["layouts"],"ids":{"layouts":["B","C"]}}` {
		t.Fatalf("%+v", e)
	}
	st.Update("desktop", func(s *state.State) {
		a, _ := s.Layouts.Get("A")
		name := "renamed"
		a.Name = &name
		s.Layouts.Set("A", a)
	})
	if e := next(t, ev); e.Data != `{"origin":"desktop","keys":["layouts"],"ids":{"layouts":["A"]}}` {
		t.Fatalf("%+v", e)
	}
	// A change without layouts has no ids.
	patch(t, srv, `{"watchlists":{}}`)
	if e := next(t, ev); e.Data != `{"origin":"http","keys":["watchlists"]}` {
		t.Fatalf("%+v", e)
	}
}

func TestGetStateByIds(t *testing.T) {
	srv, _ := newTestServer(t)
	withLayouts(t, srv)
	patch(t, srv, `{"layouts":{"a,b":{"name":"comma"}}}`)
	stateIs(t, srv, "/api/state?keys=layouts&ids=B", `{"layouts":{"B":`+layoutB+`}}`)
	stateIs(t, srv, "/api/state?keys=layouts,layoutId&ids=B,A,gone", `{"layoutId":"A","layouts":{"A":`+layoutA+`,"B":`+layoutB+`}}`)
	stateIs(t, srv, "/api/state?keys=layouts&ids=gone", `{"layouts":{}}`)
	stateIs(t, srv, "/api/state?keys=layouts&ids=", `{"layouts":{}}`)
	stateIs(t, srv, "/api/state?keys=layouts&id=a%2Cb&id=B", `{"layouts":{"B":`+layoutB+`,"a,b":{"name":"comma"}}}`)
	stateIs(t, srv, "/api/state?keys=watchlists&ids=B", `{"watchlists":{"Main":["X"]}}`)
	stateIs(t, srv, "/api/state?keys=layouts", `{"layouts":{"A":`+layoutA+`,"B":`+layoutB+`,"a,b":{"name":"comma"}}}`)
}
