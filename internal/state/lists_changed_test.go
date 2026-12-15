package state

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

// listsStore is a store with watchlists and flags, and a patch from a page that read them before the
// desktop app changed them.
func listsStore(t *testing.T, lists string) *Store {
	t.Helper()
	delay(t, time.Hour)
	dir := t.TempDir()
	write(t, dir, `{"watchlists":`+lists+`,"watchlistFlags":{"red":["AAPL"]},"settings":{"theme":"dark","look":{"grid":"both","marginTop":10}}}`)
	return open(t, dir)
}

// A page adds a symbol to one watchlist. Its copy of the lists is from before the desktop app added a
// symbol to the same list and to another, and made a third. Sent whole, the page's lists took all of that
// back. Sent as what it changed, they leave it.
func TestWatchlistsAreMergedByListAndSymbol(t *testing.T) {
	st := listsStore(t, `{"Main":["AAPL","MSFT"],"Other":["O"]}`)
	st.Update("desktop", func(s *State) {
		s.Watchlists.Set("Main", []string{"AAPL", "DESK", "MSFT"})
		s.Watchlists.Set("Other", []string{"O", "DESK2"})
		s.Watchlists.Set("New", []string{"N"})
	})
	mustPatch(t, st, `{"listsChanged":{"watchlists":{"Main":{"from":["AAPL","MSFT"],"to":["AAPL","MSFT","PAGE"]}}}}`)
	isJSON(t, "the watchlists", st.Get("watchlists"), `{"Main":["AAPL","DESK","MSFT","PAGE"],"Other":["O","DESK2"],"New":["N"]}`)
	if st.Get("listsChanged") != nil {
		t.Error("listsChanged is stored")
	}
	// What the page took out is out, also when the other side moved it, and what the other side took out
	// stays out.
	mustPatch(t, st, `{"listsChanged":{"watchlists":{"Main":{"from":["AAPL","DESK","MSFT","PAGE","GONE"],"to":["DESK","MSFT","PAGE","GONE"]}}}}`)
	isJSON(t, "the watchlists", st.Get("watchlists"), `{"Main":["DESK","MSFT","PAGE"],"Other":["O","DESK2"],"New":["N"]}`)
	// The page's order, when it changed the order: what was added elsewhere follows the entry it followed.
	st.Update("desktop", func(s *State) { s.Watchlists.Set("Main", []string{"DESK", "D2", "MSFT", "PAGE"}) })
	mustPatch(t, st, `{"listsChanged":{"watchlists":{"Main":{"from":["DESK","MSFT","PAGE"],"to":["PAGE","MSFT","DESK"]}}}}`)
	isJSON(t, "the watchlists", st.Get("watchlists"), `{"Main":["PAGE","MSFT","DESK","D2"],"Other":["O","DESK2"],"New":["N"]}`)
	// A section row is an entry like a symbol.
	mustPatch(t, st, `{"listsChanged":{"watchlists":{"Main":{"from":["PAGE","MSFT","DESK","D2"],"to":["###TECH","PAGE","MSFT","###REST","DESK","D2"]}}}}`)
	isJSON(t, "the watchlists", st.Get("watchlists"), `{"Main":["###TECH","PAGE","MSFT","###REST","DESK","D2"],"Other":["O","DESK2"],"New":["N"]}`)
	// The flags go the same way, by colour.
	if err := st.Patch("desktop", patch{"watchlistFlags": json.RawMessage(`{"red":["AAPL","DESK"]}`)}); err != nil {
		t.Fatal(err)
	}
	mustPatch(t, st, `{"listsChanged":{"watchlistFlags":{"red":{"from":["AAPL"],"to":["AAPL","PAGE"]},"blue":{"to":["B"]}}}}`)
	isJSON(t, "the flags", st.Get("watchlistFlags"), `{"red":["AAPL","PAGE","DESK"],"blue":["B"]}`)
}

// Lists that are deleted and renamed.
func TestWatchlistsDeletedAndRenamed(t *testing.T) {
	st := listsStore(t, `{"Main":["AAPL"],"Other":["O"],"Third":["T"]}`)
	// The page deletes one, and the desktop's symbol in another stays.
	st.Update("desktop", func(s *State) { s.Watchlists.Set("Main", []string{"AAPL", "DESK"}) })
	mustPatch(t, st, `{"listsChanged":{"watchlists":{"Other":null}}}`)
	isJSON(t, "the watchlists", st.Get("watchlists"), `{"Main":["AAPL","DESK"],"Third":["T"]}`)
	// The page renames one, with a symbol of its own: the list keeps its place and the desktop's symbol. Each
	// side's new symbol follows the one it followed, the sender's first.
	mustPatch(t, st, `{"listsChanged":{"watchlists":{"Core":{"was":"Main","from":["AAPL"],"to":["AAPL","PAGE"]}}}}`)
	isJSON(t, "the watchlists", st.Get("watchlists"), `{"Core":["AAPL","PAGE","DESK"],"Third":["T"]}`)
	// A list that was deleted elsewhere and that the page changed is made again, as the page has it.
	st.Update("desktop", func(s *State) { s.Watchlists.Delete("Third") })
	mustPatch(t, st, `{"listsChanged":{"watchlists":{"Third":{"from":["T"],"to":["T","PAGE"]}}}}`)
	isJSON(t, "the watchlists", st.Get("watchlists"), `{"Core":["AAPL","PAGE","DESK"],"Third":["T","PAGE"]}`)
	// A rename to a name that someone else has given a list meanwhile: one list, with the symbols of both.
	mustPatch(t, st, `{"listsChanged":{"watchlists":{"Third":{"was":"Core","from":["AAPL","DESK","PAGE"],"to":["AAPL","DESK","PAGE"]}}}}`)
	isJSON(t, "the watchlists", st.Get("watchlists"), `{"Third":["AAPL","PAGE","DESK","T"]}`)
	// Deleting a list that is gone does nothing, and the last list can go.
	mustPatch(t, st, `{"listsChanged":{"watchlists":{"Nope":null,"Third":null}}}`)
	isJSON(t, "the watchlists", st.Get("watchlists"), `{}`)
}

// A stored list that isn't one of different strings can't be merged, and is replaced by the sender's.
func TestAWatchlistThatIsNoListOfSymbols(t *testing.T) {
	st := listsStore(t, `{"Main":["AAPL","AAPL"],"Odd":7}`)
	mustPatch(t, st, `{"listsChanged":{"watchlists":{"Main":{"from":["AAPL"],"to":["AAPL","PAGE"]},"Odd":{"to":["X"]}}}}`)
	isJSON(t, "the watchlists", st.Get("watchlists"), `{"Main":["AAPL","PAGE"],"Odd":["X"]}`)
	for _, bad := range []string{
		`{"listsChanged":[]}`,
		`{"listsChanged":{"layouts":{}}}`,
		`{"listsChanged":{"watchlists":[]}}`,
		`{"listsChanged":{"watchlists":{"Main":{"from":[]}}}}`,
		`{"listsChanged":{"watchlists":{"Main":{"to":null}}}}`,
		`{"listsChanged":{"watchlists":{"Main":{"to":[],"was":3}}}}`,
		`{"listsChanged":{"watchlists":{"Main":7}}}`,
		`{"settingsKeysChanged":[]}`,
		`{"settingsKeysChanged":{"look":7}}`,
	} {
		var p patch
		json.Unmarshal([]byte(bad), &p)
		if err := st.Patch("http", p); !errors.Is(err, ErrBadPatch) {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

// DiffLists and ChangeLists are each other's other half: a writer's change, put into lists that nobody
// else changed, gives the writer's lists.
func TestDiffListsAndChangeLists(t *testing.T) {
	for _, c := range []struct{ sent, now, want string }{
		{`{"A":["x"],"B":["y"]}`, `{"A":["x"],"B":["y"]}`, ``},
		{`{"A":["x"],"B":["y"]}`, `{"A":["x","z"],"B":["y"]}`, `{"A":{"from":["x"],"to":["x","z"]}}`},
		{`{"A":["x"],"B":["y"]}`, `{"A":["x"]}`, `{"B":null}`},
		{`{"A":["x"],"B":["y"]}`, `{"C":["x","q"],"B":["y"]}`, `{"C":{"from":["x"],"to":["x","q"],"was":"A"}}`},
		{`{"A":["x"],"B":["y"]}`, `{"C":["other"],"B":["y"]}`, `{"C":{"to":["other"]},"A":null}`},
		{`{"A":["x"]}`, `{"A":["x"],"N":[]}`, `{"N":{"to":[]}}`},
		{``, `{"A":["x"]}`, `{"A":{"to":["x"]}}`},
	} {
		got := DiffLists(json.RawMessage(c.sent), json.RawMessage(c.now))
		if c.want == "" {
			if got != nil {
				t.Errorf("DiffLists(%s, %s) is %s", c.sent, c.now, got)
			}
			continue
		}
		isJSON(t, "DiffLists("+c.sent+", "+c.now+")", got, c.want)
		isJSON(t, "ChangeLists of "+string(got), ChangeLists(json.RawMessage(c.sent), got), c.now)
	}
}

// One setting of the chart look, changed by a sender whose copy of the look is older than another setting
// that the desktop app changed in it. Sent as a member, the look took that back.
func TestTheLookIsChangedByKey(t *testing.T) {
	st := listsStore(t, `{}`)
	st.Update("desktop", func(s *State) {
		l := *s.Settings.Look
		l.MarginTop = ptr(33)
		s.Settings.Look = &l
	})
	mustPatch(t, st, `{"settingsKeysChanged":{"look":{"grid":"none","up":"#0f0"}}}`)
	isJSON(t, "the settings", st.Get("settings"), `{"theme":"dark","look":{"grid":"none","marginTop":33,"up":"#0f0"}}`)
	// null takes a key out, and a member that the store doesn't have is made.
	mustPatch(t, st, `{"settingsKeysChanged":{"look":{"up":null},"future":{"a":1}},"settingsChanged":{"bars":300}}`)
	isJSON(t, "the settings", st.Get("settings"), `{"theme":"dark","look":{"grid":"none","marginTop":33},"future":{"a":1},"bars":300}`)
	if st.Get("settingsKeysChanged") != nil {
		t.Error("settingsKeysChanged is stored")
	}
	// DiffSettings says a changed object by key and anything else by member.
	changed, keys := DiffSettings(json.RawMessage(`{"theme":"dark","look":{"grid":"both","up":"red"},"list":[1]}`),
		json.RawMessage(`{"theme":"light","look":{"grid":"none"},"list":[2],"made":{"k":1}}`))
	isJSON(t, "the members", changed, `{"theme":"light","list":[2]}`)
	isJSON(t, "the keys", keys, `{"look":{"grid":"none","up":null},"made":{"k":1}}`)
	isJSON(t, "ChangeSettings", ChangeSettings(json.RawMessage(`{"theme":"dark","look":{"grid":"both","up":"red","marginTop":5}}`), changed, keys),
		`{"theme":"light","look":{"grid":"none","marginTop":5},"list":[2],"made":{"k":1}}`)
}
