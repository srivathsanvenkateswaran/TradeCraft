package screener

import (
	"cmp"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"tradecraft/internal/market"
	"tradecraft/internal/state"
)

// Saved screens are the state's "screens": an object by the screen's id, each
//
//	{"id":"s…","name":"Big and cheap","market":"us","tab":"overview","columns":["close",…],
//	 "filters":[{"column":"market_cap","op":">","value":10000000000}],"sort":"change","desc":true}
//
// with the filters as market.ScreenFilter. Keys this version doesn't know are kept at both levels, and an
// entry that isn't a screen is left alone.

// The keys of a screen and of a filter that this version reads.
var (
	scrScreenKeys = []string{"id", "name", "market", "tab", "columns", "filters", "sort", "desc"}
	scrFilterKeys = []string{"column", "op", "value", "value2", "text", "rules"}
)

// scrParse reads a saved screen; false for what isn't one.
func scrParse(raw json.RawMessage) (screen, bool) {
	var all map[string]json.RawMessage
	if err := json.Unmarshal(raw, &all); err != nil || all == nil {
		return screen{}, false
	}
	var s screen
	str := func(key string, to *string) {
		if v, ok := all[key]; ok {
			json.Unmarshal(v, to) // what isn't a string stays ""
		}
	}
	str("id", &s.ID)
	str("name", &s.Name)
	str("market", &s.Market)
	str("tab", &s.Tab)
	str("sort", &s.Sort)
	if v, ok := all["desc"]; ok {
		json.Unmarshal(v, &s.Desc)
	}
	if v, ok := all["columns"]; ok {
		json.Unmarshal(v, &s.Columns)
	}
	if v, ok := all["filters"]; ok {
		var list []json.RawMessage
		json.Unmarshal(v, &list)
		for _, one := range list {
			var f market.ScreenFilter
			var keys map[string]json.RawMessage
			if json.Unmarshal(one, &keys) != nil || keys == nil {
				continue
			}
			json.Unmarshal(one, &f)
			for _, k := range scrFilterKeys {
				delete(keys, k)
			}
			if len(keys) == 0 {
				keys = nil
			}
			s.Filters = append(s.Filters, f)
			s.filterExtra = append(s.filterExtra, keys)
		}
	}
	if s.Market == "" {
		return screen{}, false
	}
	for _, k := range scrScreenKeys {
		delete(all, k)
	}
	if len(all) > 0 {
		s.Extra = all
	}
	return s, true
}

// marshal is the screen as it is saved.
func (s screen) marshal() json.RawMessage {
	out := map[string]json.RawMessage{}
	for k, v := range s.Extra {
		out[k] = v
	}
	put := func(key string, v any) {
		if b, err := json.Marshal(v); err == nil {
			out[key] = b
		}
	}
	if s.ID != "" {
		put("id", s.ID)
	}
	put("name", s.Name)
	put("market", s.Market)
	if s.Tab != "" {
		put("tab", s.Tab)
	}
	if len(s.Columns) > 0 {
		put("columns", s.Columns)
	}
	if len(s.Filters) > 0 {
		filters := make([]map[string]json.RawMessage, len(s.Filters))
		for i, f := range s.Filters {
			one := map[string]json.RawMessage{}
			if i < len(s.filterExtra) {
				for k, v := range s.filterExtra[i] {
					one[k] = v
				}
			}
			var own map[string]json.RawMessage
			if b, err := json.Marshal(f); err == nil {
				json.Unmarshal(b, &own)
			}
			for k, v := range own {
				one[k] = v
			}
			filters[i] = one
		}
		put("filters", filters)
	}
	if s.Sort != "" {
		put("sort", s.Sort)
	}
	if s.Desc {
		put("desc", true)
	}
	b, err := json.Marshal(out)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return b
}

// scrSaved is the market's saved screens, by name. view is the Env's View; nil has none.
func scrSaved(view func(func(*state.State)), mkt string) []screen {
	if view == nil {
		return nil
	}
	var out []screen
	view(func(st *state.State) {
		for id, raw := range st.Screens {
			s, ok := scrParse(raw)
			if !ok || s.Market != mkt {
				continue
			}
			s.ID = id
			out = append(out, s)
		}
	})
	slices.SortFunc(out, func(a, b screen) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})
	return out
}

// scrSave saves the screen in one update, under its id or a new one, and returns it with the id. Without
// a state (update is nil) nothing is saved and the screen comes back as it was.
func scrSave(view, update func(func(*state.State)), s screen, now time.Time) screen {
	if update == nil {
		return s
	}
	update(func(st *state.State) {
		if s.ID == "" {
			base := "s" + strconv.FormatInt(now.UnixMilli(), 36)
			s.ID = base
			for n := 2; ; n++ {
				if _, taken := st.Screens[s.ID]; !taken {
					break
				}
				s.ID = base + "-" + strconv.Itoa(n)
			}
		}
		if st.Screens == nil {
			st.Screens = map[string]json.RawMessage{}
		}
		st.Screens[s.ID] = s.marshal()
	})
	return s
}

// scrDelete takes the saved screen with the id away, in one update.
func scrDelete(update func(func(*state.State)), id string) {
	if update == nil || id == "" {
		return
	}
	update(func(st *state.State) { delete(st.Screens, id) })
}
