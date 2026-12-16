package screener

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/market"
	"tradecraft/internal/state"
)

// scrMemState is a state in memory that counts its updates.
type scrMemState struct {
	st      state.State
	updates int
}

func (m *scrMemState) view(fn func(*state.State)) { fn(&m.st) }
func (m *scrMemState) update(fn func(*state.State)) {
	m.updates++
	fn(&m.st)
}

// A screen is saved in the state's "screens" by its id, in one update, and opens as it was saved.
func TestSaveAndOpenAScreen(t *testing.T) {
	mem := &scrMemState{}
	s := defaultScreen("us")
	s.Name = "Big and cheap"
	s.addFilter(market.ScreenFilter{Column: "market_cap", Op: ">", Value: 1e10})
	s.addFilter(market.ScreenFilter{Column: "change", Op: "between", Value: -2, Value2: 2})
	s.Sort, s.Desc = "change", true
	now := time.Date(2026, 12, 16, 9, 30, 0, 0, time.UTC)
	saved := scrSave(mem.view, mem.update, s, now)
	if mem.updates != 1 || saved.ID == "" || len(mem.st.Screens) != 1 {
		t.Fatalf("%d updates, id %q, screens %v", mem.updates, saved.ID, mem.st.Screens)
	}
	raw := string(mem.st.Screens[saved.ID])
	for _, want := range []string{`"name":"Big and cheap"`, `"market":"us"`, `"sort":"change"`, `"desc":true`, `"tab":"overview"`, `"column":"market_cap"`, `"value2":2`} {
		if !strings.Contains(raw, want) {
			t.Errorf("the saved screen %s lacks %s", raw, want)
		}
	}
	list := scrSaved(mem.view, "us")
	if len(list) != 1 || list[0].ID != saved.ID || list[0].Name != "Big and cheap" || len(list[0].Filters) != 2 || list[0].Sort != "change" || !list[0].Desc {
		t.Fatalf("the saved screens are %+v", list)
	}
	if q := list[0].query(0, 100); len(q.Filters) != 2 || q.Filters[1].Value2 != 2 || q.Sort != "change" {
		t.Errorf("the opened screen asks %+v", q)
	}
	// Another market's menu doesn't have it.
	if got := scrSaved(mem.view, "crypto-pairs"); len(got) != 0 {
		t.Errorf("the crypto pairs' screens are %+v", got)
	}
	// Saved again it keeps its id; a second screen gets another; they are listed by name.
	saved.Sort = ""
	again := scrSave(mem.view, mem.update, saved, now)
	other := defaultScreen("us")
	other.Name = "A first"
	second := scrSave(mem.view, mem.update, other, now)
	if again.ID != saved.ID || second.ID == saved.ID || mem.updates != 3 || len(mem.st.Screens) != 2 {
		t.Fatalf("ids %q %q %q, %d updates", saved.ID, again.ID, second.ID, mem.updates)
	}
	var names []string
	for _, x := range scrSaved(mem.view, "us") {
		names = append(names, x.Name)
	}
	if !slices.Equal(names, []string{"A first", "Big and cheap"}) {
		t.Errorf("the screens are listed as %v", names)
	}
	scrDelete(mem.update, saved.ID)
	if mem.updates != 4 || len(mem.st.Screens) != 1 {
		t.Errorf("after the delete: %d updates, %v", mem.updates, mem.st.Screens)
	}
	// Without a state nothing is kept, and nothing breaks.
	if got := scrSave(nil, nil, s, now); got.ID != "" {
		t.Errorf("a screen was saved without a state: %+v", got)
	}
	if got := scrSaved(nil, "us"); got != nil {
		t.Errorf("screens without a state: %+v", got)
	}
}

// A screen saved by a later version, or for a market with other columns, opens with what this version can
// show and keeps the rest as it was saved: a column and a tab it doesn't know, a filter on a column it
// doesn't know with keys it doesn't know, and keys of the screen itself.
func TestASavedScreenKeepsWhatItCantShow(t *testing.T) {
	const later = `{"id":"s9","name":"From later","market":"us","tab":"valuation",
		"columns":["close","perf_1y","market_cap"],
		"filters":[{"column":"pe","op":"<","value":15,"x-basis":"ttm"},{"column":"market_cap","op":">","value":10000000000}],
		"sort":"pe","desc":true,"x-view":"chart"}`
	mem := &scrMemState{st: state.State{Screens: map[string]json.RawMessage{"s9": json.RawMessage(later), "bad": json.RawMessage(`[1]`)}}}
	list := scrSaved(mem.view, "us")
	if len(list) != 1 {
		t.Fatalf("the screens are %+v", list)
	}
	s := list[0]
	q := s.query(0, 100)
	if !slices.Equal(q.Columns, []string{"close", "market_cap"}) || len(q.Filters) != 1 || q.Filters[0].Column != "market_cap" || q.Sort != "" {
		t.Errorf("the screen asks %+v", q)
	}
	if s.shownTab() != tabOverview {
		t.Errorf("an unknown tab shows as %q", s.shownTab())
	}
	// Changed and saved, it still has all of it.
	s.addFilter(market.ScreenFilter{Column: "change", Op: ">", Value: 1})
	scrSave(mem.view, mem.update, s, time.Now())
	var back map[string]json.RawMessage
	if err := json.Unmarshal(mem.st.Screens["s9"], &back); err != nil {
		t.Fatal(err)
	}
	got := string(mem.st.Screens["s9"])
	for _, want := range []string{`"perf_1y"`, `"x-basis":"ttm"`, `"column":"pe"`, `"x-view":"chart"`, `"tab":"valuation"`, `"sort":"pe"`, `"column":"change"`} {
		if !strings.Contains(got, want) {
			t.Errorf("the screen saved again lacks %s: %s", want, got)
		}
	}
	if string(mem.st.Screens["bad"]) != `[1]` {
		t.Error("an entry that isn't a screen was changed")
	}
	// A filter taken away is the one that was shown, not the kept one before it.
	s.removeFilter(1) // market_cap
	if len(s.Filters) != 2 || s.Filters[0].Column != "pe" || s.Filters[1].Column != "change" {
		t.Errorf("after the removal: %+v", s.Filters)
	}
	b := s.marshal()
	if !strings.Contains(string(b), `"x-basis":"ttm"`) || strings.Contains(string(b), `"market_cap","op"`) {
		t.Errorf("the kept filter lost its keys, or the wrong one went: %s", b)
	}
	// A new tab keeps the columns it doesn't know after its own.
	s.setTab(tabTechnicals)
	if !slices.Contains(s.Columns, "perf_1y") || s.Columns[0] != "close" || s.Tab != tabTechnicals {
		t.Errorf("after a tab switch: %v", s.Columns)
	}
}
