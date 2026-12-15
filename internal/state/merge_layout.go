package state

import (
	"encoding/json"
	"slices"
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
//   - "draft" is the working copy while there is one, and the layout's own fields are it while there is none.
//     So a draft is merged as an edit of the working copy, whichever of the two had it on each side
//     (mergeDraft): an edit made where no draft was yet is also in the draft that the other side started, and
//     the next save of that draft doesn't take the edit back.
//
// A grid change adds charts to the list or leaves some beyond the grid, where they stay in the file. A merge
// never moves a chart to another index. The merged list has the charts that both sides have, and beyond
// those every chart up to the last one that either side added or changed: a chart that one side removed is
// gone only when the other side did nothing to it or to a chart after it.
//
// MergeLayouts is the same for a writer that doesn't know which of several copies the stored layout was
// when its own was made from it, as after a PATCH that got no answer: bases has what the server had before
// that PATCH and what the PATCH would have left there. The writer changed what differs from any of them,
// and the other side what differs from all of them. When theirs is one of them, nothing happened elsewhere
// and the merged layout is mine as it is: so an edit that the writer took back after such a PATCH is taken
// back whether the PATCH arrived or not.
func MergeLayout(base, mine, theirs json.RawMessage) (merged json.RawMessage, ok bool) {
	if _, ok := members(base); !ok {
		return nil, false
	}
	return MergeLayouts([]json.RawMessage{base}, mine, theirs)
}

// MergeLayouts is MergeLayout for a layout that may be an edit of any of several copies. ok is false when
// mine or theirs isn't an object. A copy that isn't one is left out, and without copies mine counts as an
// edit of an empty layout.
func MergeLayouts(bases []json.RawMessage, mine, theirs json.RawMessage) (merged json.RawMessage, ok bool) {
	return merger{}.layouts(bases, mine, theirs)
}

// MergeLayoutsUnder is MergeLayouts for a writer whose layout the server has taken, twice at a time: two of
// its PATCHes were under way together, the server may have taken the older one last, and theirs is what it
// has after both. bases has the layouts of those PATCHes and what they were edits of. A field that is none
// of them was changed elsewhere after both, and stays: here it is the later edit. A field that is one of them
// is the writer's own older value, and becomes mine.
func MergeLayoutsUnder(bases []json.RawMessage, mine, theirs json.RawMessage) (merged json.RawMessage, ok bool) {
	return merger{under: true}.layouts(bases, mine, theirs)
}

// A merger merges with one rule for a value that both sides changed: the writer's goes over theirs, or with
// under theirs stays.
type merger struct{ under bool }

func (g merger) layouts(bases []json.RawMessage, mine, theirs json.RawMessage) (merged json.RawMessage, ok bool) {
	m, okM := members(mine)
	t, okT := members(theirs)
	if !okM || !okT {
		return nil, false
	}
	var bs [][]member
	for _, base := range bases {
		if b, ok := members(base); ok {
			if sameValue(base, theirs) {
				return mine, true
			}
			bs = append(bs, b)
		}
	}
	if len(bs) == 0 {
		bs = [][]member{nil} // an edit of nothing: what mine has goes over theirs
	}
	return g.mergeLayout(bs, m, t), true
}

// A merge3 is one value of an object after a three-way merge. nil is a key that isn't there. bases has the
// value in each copy that mine may be an edit of, and is never empty.
type merge3 func(bases []json.RawMessage, mine, theirs json.RawMessage) json.RawMessage

// draftFields are the keys of a layout that make its working copy, which StartDraft copies into a draft.
var draftFields = []string{"layout", "panes", "active", "sync", "splits", "drawings"}

func (g merger) mergeLayout(bs [][]member, m, t []member) json.RawMessage {
	return g.mergeMembers(bs, m, t, func(key string) merge3 {
		switch key {
		case "panes":
			return g.mergePanes
		case "drawings":
			return g.mergeSymbols
		case "draft":
			return func(bases []json.RawMessage, mine, theirs json.RawMessage) json.RawMessage {
				return g.mergeDraft(bs, m, t, bases, mine, theirs)
			}
		}
		return nil
	})
}

// alike is whether two values of a key are the same, where nil is a key that isn't there.
func alike(a, b json.RawMessage) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return sameValue(a, b)
}

// byMine is whether the writer changed a value: it differs from one of the copies.
func byMine(bases []json.RawMessage, mine json.RawMessage) bool {
	return slices.ContainsFunc(bases, func(b json.RawMessage) bool { return !alike(b, mine) })
}

// byTheirs is whether a value was changed elsewhere: it is none of the copies.
func byTheirs(bases []json.RawMessage, theirs json.RawMessage) bool {
	return !slices.ContainsFunc(bases, func(b json.RawMessage) bool { return alike(b, theirs) })
}

// oneSided is the merge of a value that at most one side changed, and whether it is that.
func oneSided(bases []json.RawMessage, mine, theirs json.RawMessage) (json.RawMessage, bool) {
	switch {
	case !byMine(bases, mine), alike(mine, theirs):
		return theirs, true
	case !byTheirs(bases, theirs):
		return mine, true
	}
	return nil, false
}

// mergeValue is theirs with what the writer changed. Over a value that was changed elsewhere too the
// writer's goes: its edit is the later one (with under, theirs is, and stays). A value that is an object
// everywhere counts key by key.
func (g merger) mergeValue(bases []json.RawMessage, mine, theirs json.RawMessage) json.RawMessage {
	if v, ok := oneSided(bases, mine, theirs); ok {
		return v
	}
	both := mine
	if g.under {
		both = theirs
	}
	m, okM := members(mine)
	t, okT := members(theirs)
	if !okM || !okT {
		return both
	}
	bs := make([][]member, len(bases))
	for i, base := range bases {
		var ok bool
		if bs[i], ok = members(base); !ok {
			return both
		}
	}
	return g.mergeMembers(bs, m, t, nil)
}

func valueOf(ms []member, key string) json.RawMessage {
	for _, m := range ms {
		if m.key == key {
			return m.value
		}
	}
	return nil
}

// mergeMembers is an object's merge, key by key: special gives the merge of a key that isn't mergeValue's.
// The keys are in theirs' order, and those that only the writer has follow.
func (g merger) mergeMembers(bs [][]member, m, t []member, special func(key string) merge3) json.RawMessage {
	w := &writer{b: []byte{'{'}}
	each := func(key string) {
		merge := g.mergeValue
		if special != nil {
			if f := special(key); f != nil {
				merge = f
			}
		}
		bases := make([]json.RawMessage, len(bs))
		for i, b := range bs {
			bases[i] = valueOf(b, key)
		}
		if v := merge(bases, valueOf(m, key), valueOf(t, key)); v != nil {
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

// whether is the merge of whether a key is there, for a merged value that is empty: a list of drawings that
// nobody has stays absent, and one that the writer removed isn't back as an empty one.
func whether(bases []json.RawMessage, mine, theirs json.RawMessage) bool {
	if slices.ContainsFunc(bases, func(b json.RawMessage) bool { return (b != nil) != (mine != nil) }) {
		return mine != nil
	}
	return theirs != nil
}

// mergeDraft is the merge of a layout's draft: bases, mine and theirs are the drafts, nil where a layout
// has none, and bs, m and t the layouts' members.
//
// The merged layout has a draft when both sides have one, and when one side has one that it started or
// changed: a draft that one side saved or discarded stays only if the other did something to it meanwhile,
// and is then that side's unsaved work. A draft of theirs alone that comes out as the writer's working copy
// has no such work in it, and isn't kept. Its content is the merge of the working copies, the draft or, for a
// layout without one, the fields that a draft is made of.
func (g merger) mergeDraft(bs [][]member, m, t []member, bases []json.RawMessage, mine, theirs json.RawMessage) json.RawMessage {
	if mine == nil && theirs == nil || mine == nil && !byTheirs(bases, theirs) || theirs == nil && !byMine(bases, mine) {
		return nil
	}
	working := func(layout []member, draft json.RawMessage) ([]member, bool) {
		if draft != nil {
			return members(draft)
		}
		var w []member
		for _, k := range draftFields {
			if v := valueOf(layout, k); v != nil {
				w = append(w, member{k, v})
			}
		}
		return w, true
	}
	wm, okM := working(m, mine)
	wt, okT := working(t, theirs)
	if !okM || !okT {
		return g.mergeValue(bases, mine, theirs)
	}
	wbs := make([][]member, len(bs))
	for i := range bs {
		var ok bool
		if wbs[i], ok = working(bs[i], bases[i]); !ok {
			return g.mergeValue(bases, mine, theirs)
		}
	}
	out := g.mergeLayout(wbs, wm, wt)
	if mine == nil {
		// Their draft has only what the writer's layout and the copies have: the writer's own earlier draft
		// with its later edits put into it, by an older PATCH of the writer's that arrived after a newer one.
		// Nothing in it is anyone's unsaved work.
		w := &writer{b: []byte{'{'}}
		for _, x := range wm {
			w.key(1, x.key)
			w.raw(x.value)
		}
		if sameValue(out, append(w.b, '}')) {
			return nil
		}
	}
	return out
}

// mergeList is mergeValue for a list of drawings, which are merged drawing by drawing: what the writer did
// to the list since each copy is put over theirs.
func (g merger) mergeList(bases []json.RawMessage, mine, theirs json.RawMessage) json.RawMessage {
	if v, ok := oneSided(bases, mine, theirs); ok {
		return v
	}
	list := func(v json.RawMessage) json.RawMessage {
		if v == nil {
			return json.RawMessage("[]")
		}
		return v
	}
	out := list(theirs)
	for _, base := range bases {
		next, ok := MergeDrawings(list(base), list(mine), out)
		if !ok {
			return g.mergeValue(bases, mine, theirs)
		}
		out = next
	}
	if string(out) == "[]" && !whether(bases, mine, theirs) {
		return nil
	}
	return out
}

// mergeSymbols is mergeValue for a layout's drawings by symbol.
func (g merger) mergeSymbols(bases []json.RawMessage, mine, theirs json.RawMessage) json.RawMessage {
	if v, ok := oneSided(bases, mine, theirs); ok {
		return v
	}
	object := func(v json.RawMessage) ([]member, bool) {
		if v == nil {
			return nil, true
		}
		return members(v)
	}
	m, okM := object(mine)
	t, okT := object(theirs)
	if !okM || !okT {
		return g.mergeValue(bases, mine, theirs)
	}
	bs := make([][]member, len(bases))
	for i, base := range bases {
		var ok bool
		if bs[i], ok = object(base); !ok {
			return g.mergeValue(bases, mine, theirs)
		}
	}
	out := g.mergeMembers(bs, m, t, func(string) merge3 { return g.mergeList })
	if string(out) == "{}" && !whether(bases, mine, theirs) {
		return nil
	}
	return out
}

// mergePanes is mergeValue for a layout's charts, by index (see MergeLayout).
func (g merger) mergePanes(bases []json.RawMessage, mine, theirs json.RawMessage) json.RawMessage {
	if v, ok := oneSided(bases, mine, theirs); ok {
		return v
	}
	list := func(v json.RawMessage) ([]json.RawMessage, bool) {
		if v == nil {
			return nil, true
		}
		return elements(v)
	}
	m, okM := list(mine)
	t, okT := list(theirs)
	if !okM || !okT {
		return g.mergeValue(bases, mine, theirs)
	}
	bs := make([][]json.RawMessage, len(bases))
	for i, base := range bases {
		var ok bool
		if bs[i], ok = list(base); !ok {
			return g.mergeValue(bases, mine, theirs)
		}
	}
	// at is chart i of each copy, nil for a copy that doesn't have it.
	at := func(i int) []json.RawMessage {
		out := make([]json.RawMessage, len(bs))
		for k, b := range bs {
			if i < len(b) {
				out[k] = b[i]
			}
		}
		return out
	}
	// The charts that both sides have, and beyond those up to the last one that a side added or changed.
	n := min(len(m), len(t))
	for i := range m {
		if byMine(at(i), m[i]) {
			n = max(n, i+1)
		}
	}
	for i := range t {
		if byTheirs(at(i), t[i]) {
			n = max(n, i+1)
		}
	}
	if n == 0 && !whether(bases, mine, theirs) {
		return nil
	}
	out := make([]json.RawMessage, n)
	for i := range out {
		switch {
		case i < len(t) && i < len(m):
			out[i] = g.mergePane(at(i), m[i], t[i])
		case i < len(t):
			out[i] = t[i]
		default:
			out[i] = m[i]
		}
	}
	return joinList(out)
}

// mergePane is one chart's merge, field by field. A copy that doesn't have the chart counts as one without
// fields: both sides added it then.
func (g merger) mergePane(bases []json.RawMessage, mine, theirs json.RawMessage) json.RawMessage {
	m, okM := members(mine)
	t, okT := members(theirs)
	if !okM || !okT {
		return g.mergeValue(bases, mine, theirs)
	}
	bs := make([][]member, len(bases))
	for i, base := range bases {
		var ok bool
		if bs[i], ok = members(base); !ok && base != nil {
			return g.mergeValue(bases, mine, theirs)
		}
	}
	return g.mergeMembers(bs, m, t, func(key string) merge3 {
		if key == "drawings" {
			return g.mergeList
		}
		return nil
	})
}
