package state

import (
	"encoding/json"
)

// MergeLayout is a layout for a writer that changed it from base to mine and hasn't said so yet, while the
// stored one became theirs: theirs, with what the writer did to it. The three are the layouts' JSON. ok is
// false when one of them isn't an object, and nothing can be merged.
//
// A layout goes to the server whole, and by now it holds far more than a name and a grid: each chart's
// indicators, compares and own drawings, the drawings synced in the layout, a draft. Whole, an edit of one
// field would take back whatever was done to the others since its sender last heard of them. So the edit
// counts field by field:
//
//   - A field that only one side changed, added or removed is as that side has it. One that both changed is
//     the writer's: its edit is the later one. A value that is an object in all three, as the sync switches
//     are, counts key by key in the same way, and so does every key that TradeCraft doesn't know.
//   - "panes" counts chart by chart, by index, and each chart field by field. A chart's "drawings" are merged
//     drawing by drawing (MergeDrawings).
//   - "drawings", the ones synced in the layout, count symbol by symbol, each list through MergeDrawings.
//   - "draft" is merged as the layout is. When both sides started one since base, each from the saved copy,
//     that copy is what the two drafts are edits of.
//
// A grid change adds charts to the list or leaves some beyond the grid, where they stay in the file. So a
// merge never moves a chart to another index and never removes one: the merged list has every chart of
// theirs, then the writer's charts beyond those when the writer added or changed one of them. A chart that
// theirs no longer has and the writer left alone stays gone; one that the writer's list no longer has stays.
func MergeLayout(base, mine, theirs json.RawMessage) (merged json.RawMessage, ok bool) {
	b, okB := members(base)
	m, okM := members(mine)
	t, okT := members(theirs)
	if !okB || !okM || !okT {
		return nil, false
	}
	return mergeLayout(b, m, t), true
}

// A merge3 is one value of an object after a three-way merge. nil is a key that isn't there.
type merge3 func(base, mine, theirs json.RawMessage) json.RawMessage

// draftFields are the keys of a layout that make its working copy, which StartDraft copies into a draft.
var draftFields = []string{"layout", "panes", "active", "sync", "splits", "drawings"}

func mergeLayout(b, m, t []member) json.RawMessage {
	return mergeMembers(b, m, t, func(key string) merge3 {
		switch key {
		case "panes":
			return mergePanes
		case "drawings":
			return mergeSymbols
		case "draft":
			return func(base, mine, theirs json.RawMessage) json.RawMessage {
				db, okB := members(base)
				dm, okM := members(mine)
				dt, okT := members(theirs)
				if !okM || !okT {
					return mergeValue(base, mine, theirs)
				}
				if !okB {
					// Both started a draft, of the saved copy as it was.
					if base != nil {
						return mergeValue(base, mine, theirs)
					}
					for _, k := range draftFields {
						if v := valueOf(b, k); v != nil {
							db = append(db, member{k, v})
						}
					}
				}
				return mergeLayout(db, dm, dt)
			}
		}
		return nil
	})
}

// mergeValue is theirs with what turned base into mine, where the writer's change goes over theirs. nil is
// a key that isn't there.
func mergeValue(base, mine, theirs json.RawMessage) json.RawMessage {
	v, _ := changeValue(theirs, base, mine, true)
	return v
}

func valueOf(ms []member, key string) json.RawMessage {
	for _, m := range ms {
		if m.key == key {
			return m.value
		}
	}
	return nil
}

// mergeMembers is an object's three-way merge, key by key: special gives the merge of a key that isn't
// mergeValue's. The keys are in theirs' order, and those that only the writer has follow.
func mergeMembers(b, m, t []member, special func(key string) merge3) json.RawMessage {
	w := &writer{b: []byte{'{'}}
	each := func(key string) {
		merge := mergeValue
		if special != nil {
			if f := special(key); f != nil {
				merge = f
			}
		}
		if v := merge(valueOf(b, key), valueOf(m, key), valueOf(t, key)); v != nil {
			w.key(1, key)
			w.raw(v)
		}
	}
	for _, x := range t {
		each(x.key)
	}
	for _, x := range m {
		if valueOf(t, x.key) == nil {
			each(x.key)
		}
	}
	w.b = append(w.b, '}')
	return w.b
}

// oneSided is the merge of a value that at most one side changed, and whether it is that.
func oneSided(base, mine, theirs json.RawMessage) (json.RawMessage, bool) {
	alike := func(a, b json.RawMessage) bool {
		if a == nil || b == nil {
			return a == nil && b == nil
		}
		return sameValue(a, b)
	}
	switch {
	case alike(base, mine), alike(mine, theirs):
		return theirs, true
	case alike(base, theirs):
		return mine, true
	}
	return nil, false
}

// whether is the merge of whether a key is there, for a merged value that is empty: a list of drawings that
// nobody has stays absent, and one that the writer removed isn't back as an empty one.
func whether(base, mine, theirs json.RawMessage) bool {
	if (mine != nil) != (base != nil) {
		return mine != nil
	}
	return theirs != nil
}

// mergeList is mergeValue for a list of drawings, which are merged drawing by drawing.
func mergeList(base, mine, theirs json.RawMessage) json.RawMessage {
	if v, ok := oneSided(base, mine, theirs); ok {
		return v
	}
	list := func(v json.RawMessage) json.RawMessage {
		if v == nil {
			return json.RawMessage("[]")
		}
		return v
	}
	out, ok := MergeDrawings(list(base), list(mine), list(theirs))
	if !ok {
		return mergeValue(base, mine, theirs)
	}
	if string(out) == "[]" && !whether(base, mine, theirs) {
		return nil
	}
	return out
}

// mergeSymbols is mergeValue for a layout's drawings by symbol.
func mergeSymbols(base, mine, theirs json.RawMessage) json.RawMessage {
	if v, ok := oneSided(base, mine, theirs); ok {
		return v
	}
	var ms [3][]member
	for i, v := range []json.RawMessage{base, mine, theirs} {
		if v == nil {
			continue
		}
		var ok bool
		if ms[i], ok = members(v); !ok {
			return mergeValue(base, mine, theirs)
		}
	}
	out := mergeMembers(ms[0], ms[1], ms[2], func(string) merge3 { return mergeList })
	if string(out) == "{}" && !whether(base, mine, theirs) {
		return nil
	}
	return out
}

// mergePanes is mergeValue for a layout's charts: by index, and no chart is removed (see MergeLayout).
func mergePanes(base, mine, theirs json.RawMessage) json.RawMessage {
	if v, ok := oneSided(base, mine, theirs); ok {
		return v
	}
	var lists [3][]json.RawMessage
	for i, v := range []json.RawMessage{base, mine, theirs} {
		if v == nil {
			continue
		}
		if len(v) == 0 || v[0] != '[' || json.Unmarshal(v, &lists[i]) != nil {
			return mergeValue(base, mine, theirs)
		}
	}
	b, m, t := lists[0], lists[1], lists[2]
	n := len(t)
	for i := range m {
		if i >= len(b) || !sameValue(b[i], m[i]) {
			n = max(n, i+1)
		}
	}
	if n == 0 && !whether(base, mine, theirs) {
		return nil
	}
	w := &writer{b: []byte{'['}}
	for i := range n {
		if i > 0 {
			w.b = append(w.b, ',')
		}
		switch {
		case i < len(t) && i < len(m):
			var was json.RawMessage
			if i < len(b) {
				was = b[i]
			}
			w.raw(mergePane(was, m[i], t[i]))
		case i < len(t):
			w.raw(t[i])
		default:
			w.raw(m[i])
		}
	}
	w.b = append(w.b, ']')
	return w.b
}

// mergePane is one chart's merge, field by field. base is nil for a chart that both sides added.
func mergePane(base, mine, theirs json.RawMessage) json.RawMessage {
	m, okM := members(mine)
	t, okT := members(theirs)
	b, okB := members(base)
	if !okM || !okT || !okB && base != nil {
		return mergeValue(base, mine, theirs)
	}
	return mergeMembers(b, m, t, func(key string) merge3 {
		if key == "drawings" {
			return mergeList
		}
		return nil
	})
}
