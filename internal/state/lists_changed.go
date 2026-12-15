package state

import (
	"encoding/json"
	"slices"
)

// The watchlists are one key with many lists, each with many symbols, and a sender whose copy is older than
// what another writer added would take that back with one symbol of its own. So a patch can say what it
// changed in them, under a key that is never stored:
//
//	"listsChanged": {"watchlists": {
//	    "Main":  {"from":["AAPL","MSFT"], "to":["AAPL","MSFT","TSLA"]},
//	    "Tech":  {"was":"Other", "from":["NVDA"], "to":["NVDA"]},
//	    "Old":   null }}
//
// A list comes as the sender had it from the store ("from", left out for a list that it made) and as it has
// it now ("to"), and the store puts the difference into its own list (mergeStrings): what the sender added
// and took out, and its order when it changed the order. Symbols that someone else added stay. null removes
// a list, with whatever it has by then. "was" is the name that the sender had the list under, when it
// renamed it: the stored list of that name gets the new one, in its place. A list that the store no longer
// has, deleted elsewhere or renamed, is made again as the sender has it.
//
// The entries are compared as text, so a section row ("###NAME") is an entry like a symbol, and keeps its
// place among the symbols as they do. "watchlistFlags", by colour a list of symbols, goes the same way. A
// value that isn't a list of different strings, on either side, is replaced by "to".
const keyListsChanged = "listsChanged"

// ListsChangedKey is the key of a patch that says what changed in the watchlists.
const ListsChangedKey = keyListsChanged

// listKeys are the top-level keys that "listsChanged" can change.
var listKeys = []string{"watchlists", "watchlistFlags"}

// ListKeys is the top-level keys that hold lists of symbols by name.
func ListKeys() []string { return slices.Clone(listKeys) }

type listChange struct {
	From json.RawMessage `json:"from,omitempty"`
	To   json.RawMessage `json:"to"`
	Was  string          `json:"was,omitempty"`
}

// strings is a JSON list of different strings. ok is false for anything else. No value is an empty list.
func stringsOf(v json.RawMessage) (list []string, ok bool) {
	if len(v) == 0 {
		return nil, true
	}
	if json.Unmarshal(v, &list) != nil || list == nil {
		return nil, false
	}
	seen := map[string]bool{}
	for _, s := range list {
		if seen[s] {
			return nil, false
		}
		seen[s] = true
	}
	return list, true
}

// mergeStrings is theirs with what mine did to base: without the entries that mine took out and with the
// ones it added, each after the entry it follows in mine. When mine has the entries of base in another
// order, the order is mine's, and what theirs added goes after the entry it follows in theirs.
func mergeStrings(base, mine, theirs []string) []string {
	in := func(list []string) map[string]bool {
		m := make(map[string]bool, len(list))
		for _, s := range list {
			m[s] = true
		}
		return m
	}
	inBase, inMine, inTheirs := in(base), in(mine), in(theirs)
	keep := func(s string) bool {
		if inBase[s] {
			return inMine[s] && inTheirs[s]
		}
		return inMine[s] || inTheirs[s]
	}
	common := func(list []string) (out []string) {
		for _, s := range list {
			if inBase[s] && inMine[s] {
				out = append(out, s)
			}
		}
		return out
	}
	lead, rest := theirs, mine
	if !slices.Equal(common(base), common(mine)) {
		lead, rest = mine, theirs
	}
	var out []string
	for _, s := range lead {
		if keep(s) {
			out = append(out, s)
		}
	}
	inOut := in(out)
	for i, s := range rest {
		if inOut[s] || !keep(s) {
			continue
		}
		// After the nearest entry before it in its own list that is there, or first.
		at := 0
		for j := i - 1; j >= 0; j-- {
			if k := slices.Index(out, rest[j]); k >= 0 {
				at = k + 1
				break
			}
		}
		out = slices.Insert(out, at, s)
		inOut[s] = true
	}
	return out
}

// changeLists is the lists stored under one key with what a patch's "listsChanged" has for that key. nil
// when there is nothing to store.
func changeLists(stored, changed json.RawMessage) json.RawMessage {
	cs, ok := members(changed)
	if !ok {
		return stored
	}
	keys, vals, ok := objectOf(stored)
	if !ok {
		vals = map[string]json.RawMessage{}
	}
	drop := func(name string) {
		delete(vals, name)
		keys = slices.DeleteFunc(keys, func(k string) bool { return k == name })
	}
	for _, c := range cs {
		if string(c.value) == "null" {
			drop(c.key)
			continue
		}
		var lc listChange
		if json.Unmarshal(c.value, &lc) != nil || len(lc.To) == 0 {
			continue // checkPatch has refused it
		}
		cur, has := vals[c.key]
		old, hadOld := vals[lc.Was]
		if lc.Was == "" || lc.Was == c.key {
			hadOld = false
		}
		switch {
		case has && hadOld:
			// Someone else made a list with the new name meanwhile: it gets what the renamed one has.
			a, okA := stringsOf(cur)
			b, okB := stringsOf(old)
			if okA && okB {
				old, _ = json.Marshal(append(slices.Clone(b), slices.DeleteFunc(a, func(s string) bool { return slices.Contains(b, s) })...))
			}
			cur = old
			drop(lc.Was)
		case hadOld:
			cur, has = old, true
			keys[slices.Index(keys, lc.Was)] = c.key
			delete(vals, lc.Was)
		}
		now := lc.To
		if has {
			base, okB := stringsOf(lc.From)
			mine, okM := stringsOf(lc.To)
			theirs, okT := stringsOf(cur)
			if okB && okM && okT {
				merged := mergeStrings(base, mine, theirs)
				if merged == nil {
					merged = []string{}
				}
				now, _ = json.Marshal(merged)
			}
		} else {
			keys = append(keys, c.key)
		}
		vals[c.key] = now
	}
	if len(keys) == 0 && stored == nil {
		return nil
	}
	return joinKeys(keys, vals)
}

// ChangeLists is the lists that a store has under one of ListKeys, stored, with what a writer did to its
// own copy of them: changed is DiffLists' answer.
func ChangeLists(stored, changed json.RawMessage) json.RawMessage {
	return changeLists(stored, changed)
}

// DiffLists is what a patch's "listsChanged" has under one of ListKeys for lists that were sent and are
// now. nil when nothing differs. A list that has another name in the same place as before, and something
// in common with the one that was there, was renamed.
func DiffLists(sent, now json.RawMessage) json.RawMessage {
	was, had, _ := objectOf(sent)
	keys, vals, _ := objectOf(now)
	out := map[string]json.RawMessage{}
	var order []string
	renamed := map[string]bool{}
	for i, k := range keys {
		before, ok := had[k]
		if ok && sameValue(before, vals[k]) {
			continue
		}
		lc := listChange{From: before, To: vals[k]}
		if !ok && i < len(was) {
			if _, still := vals[was[i]]; !still && !renamed[was[i]] && alike(had[was[i]], vals[k]) {
				lc.Was, lc.From = was[i], had[was[i]]
				renamed[was[i]] = true
			}
		}
		out[k], _ = json.Marshal(lc)
		order = append(order, k)
	}
	for _, k := range was {
		if _, ok := vals[k]; !ok && !renamed[k] {
			out[k] = json.RawMessage("null")
			order = append(order, k)
		}
	}
	if len(order) == 0 {
		return nil
	}
	return joinKeys(order, out)
}

// alike reports whether two lists are the same, or lists of strings with an entry in common, or the first
// is empty.
func alike(a, b json.RawMessage) bool {
	if sameValue(a, b) {
		return true
	}
	x, okX := stringsOf(a)
	y, okY := stringsOf(b)
	return okX && okY && (len(x) == 0 || slices.ContainsFunc(x, func(s string) bool { return slices.Contains(y, s) }))
}

// checkLists is checkPatch for "listsChanged".
func checkLists(v json.RawMessage) string {
	n := readNode(v)
	if !n.object() {
		return "isn't an object"
	}
	for i, key := range n.keys {
		if !slices.Contains(listKeys, key) {
			return "has " + key + ", which holds no lists"
		}
		lists := n.vals[i]
		if !lists.object() {
			return "has no object of lists for " + key
		}
		for j, c := range lists.vals {
			if string(c.raw) == "null" {
				continue
			}
			if !c.object() || c.get("to") == nil || string(c.get("to").raw) == "null" {
				return "has no list for " + lists.keys[j]
			}
			if was := c.get("was"); was != nil && was.kind != '"' {
				return "has a name that is no text for " + lists.keys[j]
			}
		}
	}
	return ""
}
