package server_test

import (
	"encoding/json"
	"testing"

	"tradecraft/internal/state"
)

func ptr[T any](v T) *T { return &v }

func isJSON(t *testing.T, what string, got []byte, want string) {
	t.Helper()
	if same, err := state.SameJSON(got, []byte(want)); err != nil || !same {
		t.Errorf("%s is %s; want %s (%v)", what, got, want, err)
	}
}

func layoutOf(t *testing.T, st *state.Store, id string) []byte {
	t.Helper()
	var all map[string]json.RawMessage
	if err := json.Unmarshal(st.Get("layouts"), &all); err != nil {
		t.Fatal(err)
	}
	return all[id]
}

// Finding 1 of the state audit, for a browser tab that was loaded before the browser sent only what it
// changed. It loaded layout A. The desktop app then turns autosave off, has new drawings synced in the
// layout, tries another symbol without saving, and gives the chart a drawing of its own, heights, compare
// options and a sync group. The tab's user switches the theme and changes the interval: the tab sends its
// whole settings and panes, as they were when it was loaded.
func TestAnOldBrowserTabKeepsWhatItNeverEdits(t *testing.T) {
	srv, st := newTestServer(t)
	patch(t, srv, `{"settings":{"theme":"dark"},"layoutId":"A","layouts":{"A":{"name":"a","layout":"s","panes":[{"symbol":"SAVED","tf":"1h"}],"active":0}}}`, "x-tc-client", "page1")
	st.Update("desktop", func(s *state.State) {
		s.Settings.Autosave, s.Settings.DrawingsSync = ptr(false), ptr("layout")
		a, _ := s.Layouts.Get("A")
		a.StartDraft()
		p := &a.Draft.Panes[0]
		p.Symbol = ptr("TRYING-OUT")
		p.Drawings = []state.Drawing{{ID: ptr("own1")}}
		heights := state.NewOrdered[float64]()
		heights.Set("", 3)
		p.Heights = &state.PaneHeights{ByOwner: heights}
		opts := state.NewOrdered[state.CompareOpt]()
		opts.Set("ETH", state.CompareOpt{Scale: ptr("price")})
		p.Compare, p.CompareOpts, p.SyncGroup = []string{"ETH"}, opts, ptr("g1")
		s.Layouts.Set("A", a)
	})
	// The tab's copy: the settings and the chart from before all that, with the tab's two edits.
	patch(t, srv, `{"settings":{"theme":"light","syncCrosshair":true,"syncSymbol":false},"panes":[{"symbol":"SAVED","tf":"4h","compare":["ETH"]}]}`, "X-TradeCraft-Layout", "A", "Origin", srv.URL)
	isJSON(t, "the settings", st.Get("settings"), `{"theme":"light","syncCrosshair":true,"syncSymbol":false,"autosave":false,"drawingsSync":"layout"}`)
	// Autosave is still off: the saved copy is as it was, and the draft has the tab's chart with what the
	// tab never edits.
	isJSON(t, "A", layoutOf(t, st, "A"), `{"name":"a","layout":"s","panes":[{"symbol":"SAVED","tf":"1h"}],"active":0,`+
		`"draft":{"layout":"s","panes":[{"symbol":"SAVED","tf":"4h","compare":["ETH"],"compareOpts":{"ETH":{"scale":"price"}},"heights":{"":3},"syncGroup":"g1","drawings":[{"id":"own1"}]}],"active":0}}`)

	// The page at /app takes in what others change, and says who it is. Its whole settings are its edit.
	patch(t, srv, `{"settings":{"theme":"light","syncCrosshair":true,"syncSymbol":false,"drawingsSync":"global"}}`, "x-tc-client", "page1")
	isJSON(t, "the settings", st.Get("settings"), `{"theme":"light","syncCrosshair":true,"syncSymbol":false,"drawingsSync":"global"}`)
}

// The same on a state without layouts, where the charts are the top-level ones.
func TestAnOldBrowserTabOnAStateWithoutLayouts(t *testing.T) {
	srv, st := newTestServer(t)
	patch(t, srv, `{"settings":{"theme":"dark","autosave":false},"panes":[{"symbol":"X","tf":"1h","drawings":[{"id":"own1"}],"syncGroup":"g1"},{"symbol":"Y"}]}`, "x-tc-client", "page1")
	patch(t, srv, `{"settings":{"theme":"light"},"panes":[{"symbol":"X","tf":"4h"},{"symbol":"Y","drawings":[]},{"symbol":"NEW"}]}`, "Origin", srv.URL)
	isJSON(t, "the settings", st.Get("settings"), `{"theme":"light","autosave":false}`)
	isJSON(t, "the charts", st.Get("panes"), `[{"symbol":"X","tf":"4h","drawings":[{"id":"own1"}],"syncGroup":"g1"},{"symbol":"Y"},{"symbol":"NEW"}]`)
}

// Today's browser sends what it changed, and asks first whether the server knows that form.
func TestTheBrowsersChangedFieldsOverHTTP(t *testing.T) {
	srv, st := newTestServer(t)
	var h struct{ StateChanges bool }
	if json.Unmarshal(ask(t, srv, "GET", "/api/health", "", 200), &h) != nil || !h.StateChanges {
		t.Error("/api/health doesn't say stateChanges")
	}
	patch(t, srv, `{"settings":{"theme":"dark","autosave":false},"layoutId":"A","layouts":{"A":{"layout":"s","panes":[{"symbol":"X","tf":"1h","drawings":[{"id":"own1"}]}]}}}`, "x-tc-client", "page1")
	patch(t, srv, `{"settingsChanged":{"theme":"light"},"panesChanged":{"0":{"tf":"4h"}}}`, "X-TradeCraft-Layout", "A")
	isJSON(t, "the settings", st.Get("settings"), `{"theme":"light","autosave":false,"syncCrosshair":true,"syncSymbol":false}`)
	isJSON(t, "A's draft", layoutOf(t, st, "A"), `{"layout":"s","panes":[{"symbol":"X","tf":"1h","drawings":[{"id":"own1"}]}],"draft":{"layout":"s","panes":[{"symbol":"X","tf":"4h","drawings":[{"id":"own1"}]}]}}`)
	// A layout that is gone is still refused, with what says so.
	st.Update("desktop", func(s *state.State) { s.Layouts, s.LayoutID = nil, nil })
	var refusal struct{ StaleLayout bool }
	if b := ask(t, srv, "PATCH", "/api/state", `{"panesChanged":{"0":{"tf":"1D"}}}`, 409, "X-TradeCraft-Layout", "A"); json.Unmarshal(b, &refusal) != nil || !refusal.StaleLayout {
		t.Errorf("the refusal is %s", b)
	}
}

// A script is no tab with an old copy: it sends no Origin, as a browser does with every PATCH, and what it
// sets whole is what it means, also autosave and a chart's own drawings.
func TestAScriptsWholeSettingsAreItsEdit(t *testing.T) {
	srv, st := newTestServer(t)
	patch(t, srv, `{"settings":{"theme":"dark","autosave":false,"drawingsSync":"layout"},"panes":[{"symbol":"X","drawings":[{"id":"own1"}],"syncGroup":"g1"}]}`, "x-tc-client", "page1")
	patch(t, srv, `{"settings":{"theme":"dark","autosave":true},"panes":[{"symbol":"X","drawings":[]}]}`)
	isJSON(t, "the settings", st.Get("settings"), `{"theme":"dark","autosave":true}`)
	isJSON(t, "the charts", st.Get("panes"), `[{"symbol":"X","drawings":[]}]`)
}

// A patch that can't be read is a bad request, and changes nothing.
func TestAPatchWithAWrongShapeIs400(t *testing.T) {
	srv, st := newTestServer(t)
	patch(t, srv, `{"layoutId":"A","layouts":{"A":{"name":"a","layout":"s","panes":[{"symbol":"X","drawings":[{"id":"own1"}]}]}}}`, "x-tc-client", "page1")
	before := st.Raw()
	for _, body := range []string{
		`{"layouts":{"A":{"name":"mine"}},"layoutsFrom":{"A":{"name":"a"}}}`,
		`{"layouts":{"A":{"name":"mine"}},"layoutsFrom":null}`,
		`{"layouts":{"A":7},"layoutsFrom":{"A":[{"name":"a"}]}}`,
		`{"settingsChanged":[1],"watchlists":{"w":["x"]}}`,
		`{"panesChanged":{"0":null}}`,
	} {
		var answer struct{ Error string }
		if b := ask(t, srv, "PATCH", "/api/state", body, 400, "x-tc-client", "page1"); json.Unmarshal(b, &answer) != nil || answer.Error == "" {
			t.Errorf("%s: the answer is %s", body, b)
		}
	}
	isJSON(t, "the state", st.Raw(), string(before))
	// A chart that the layout doesn't have: the sender's charts are old, and it is told to load them again.
	var refusal struct{ StaleLayout bool }
	if b := ask(t, srv, "PATCH", "/api/state", `{"panesChanged":{"1":{"tf":"1D"}}}`, 409, "X-TradeCraft-Layout", "A"); json.Unmarshal(b, &refusal) != nil || !refusal.StaleLayout {
		t.Errorf("the refusal is %s", b)
	}
}
