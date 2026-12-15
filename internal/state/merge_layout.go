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
	if !readNode(base).object() {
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
// has after both. bases has what they were edits of and the layouts of those PATCHes, oldest first. A value
// that is none of them was changed elsewhere after both, and stays: here it is the later edit. A value that
// is one of them is the writer's own older one, and becomes mine. So with a drawing: one that theirs no
// longer has was erased elsewhere and stays erased, unless a copy has it and a later copy doesn't, which is
// the writer's own erasing that the server may have taken last.
func MergeLayoutsUnder(bases []json.RawMessage, mine, theirs json.RawMessage) (merged json.RawMessage, ok bool) {
	return merger{under: true}.layouts(bases, mine, theirs)
}

// A merger merges with one rule for a value that both sides changed: the writer's goes over theirs, or with
// under theirs stays.
type merger struct{ under bool }

// keyDepth is how deep a value that TradeCraft doesn't know counts key by key. Below it the value counts
// whole: nothing that the apps write is that deep, and every level costs a comparison of all that is under it.
const keyDepth = 8

var emptyObject = &node{kind: '{', raw: json.RawMessage("{}")}

func (g merger) layouts(bases []json.RawMessage, mine, theirs json.RawMessage) (merged json.RawMessage, ok bool) {
	m, t := readNode(mine), readNode(theirs)
	if !m.object() || !t.object() {
		return nil, false
	}
	var bs []*node
	for _, base := range bases {
		if b := readNode(base); b.object() {
			bs = append(bs, b)
		}
	}
	if len(bs) == 0 {
		bs = []*node{emptyObject} // an edit of nothing: what mine has goes over theirs
	}
	return g.layout(bs, m, t, true), true
}

// A merge3 is one value of an object after a three-way merge, where nil is a key that isn't there. bases
// has the value in each copy that mine may be an edit of, and is never empty. It is the caller's, and not
// to be kept.
type merge3 func(bases []*node, mine, theirs *node) json.RawMessage

// draftFields are the keys of a layout that make its working copy, which StartDraft copies into a draft.
var draftFields = []string{"layout", "panes", "active", "sync", "splits", "drawings"}

// layout is the merge of a layout's fields, or with whole false of a working copy's, where "draft" and
// "opened" are keys like any other.
func (g merger) layout(bs []*node, m, t *node, whole bool) json.RawMessage {
	out := g.members(bs, m, t, func(key string) merge3 {
		switch {
		case key == "panes":
			return g.panes
		case key == "drawings":
			return g.symbols
		case key == "opened" && whole:
			return g.opened
		case key == "draft" && whole:
			return func([]*node, *node, *node) json.RawMessage { return nil } // below, once the rest is merged
		}
		return nil
	})
	if !whole {
		return out
	}
	draft := g.draft(bs, m, t, out)
	if draft == nil {
		return out
	}
	w := &writer{b: out[:len(out)-1]}
	w.key(1, "draft")
	return append(append(w.b, draft...), '}')
}

// byMine is whether the writer changed a value: it differs from one of the copies.
func byMine(bases []*node, mine *node) bool {
	return slices.ContainsFunc(bases, func(b *node) bool { return !sameNode(b, mine) })
}

// byTheirs is whether a value was changed elsewhere: it is none of the copies.
func byTheirs(bases []*node, theirs *node) bool {
	return !slices.ContainsFunc(bases, func(b *node) bool { return sameNode(b, theirs) })
}

// oneSided is the merge of a value that at most one side changed, and whether it is that.
func oneSided(bases []*node, mine, theirs *node) (*node, bool) {
	switch {
	case !byMine(bases, mine), sameNode(mine, theirs):
		return theirs, true
	case !byTheirs(bases, theirs):
		return mine, true
	}
	return nil, false
}

// within is oneSided for a value with drawings in it: the charts, a chart's or a symbol's list, the lists
// by symbol. With under, that theirs is as a copy has it doesn't make it the writer's own older value, to
// be replaced whole: a drawing in it may have been erased elsewhere after both PATCHes, which only a look
// at each drawing tells (list).
func (g merger) within(bases []*node, mine, theirs *node) (*node, bool) {
	if g.under && byMine(bases, mine) && !sameNode(mine, theirs) {
		return nil, false
	}
	return oneSided(bases, mine, theirs)
}

// value is theirs with what the writer changed. Over a value that was changed elsewhere too the writer's
// goes: its edit is the later one (with under, theirs is, and stays). A value that is an object on both
// sides counts key by key, down to keyDepth, and a copy that doesn't have it counts as an empty one: the
// sync switches, a chart's heights and its compare options are objects that a layout mostly doesn't have
// until one side makes them.
func (g merger) value(bases []*node, mine, theirs *node) json.RawMessage {
	return g.valueAt(0, bases, mine, theirs)
}

func (g merger) valueAt(depth int, bases []*node, mine, theirs *node) json.RawMessage {
	if v, ok := oneSided(bases, mine, theirs); ok {
		return v.text()
	}
	both := mine
	if g.under {
		both = theirs
	}
	if depth >= keyDepth || !mine.object() || !theirs.object() || slices.ContainsFunc(bases, func(b *node) bool { return b != nil && !b.object() }) {
		return both.text()
	}
	return g.members(bases, mine, theirs, func(string) merge3 {
		return func(bs []*node, m, t *node) json.RawMessage { return g.valueAt(depth+1, bs, m, t) }
	})
}

// members is the merge of two objects, key by key: special gives the merge of a key that isn't value's. A
// copy that is nil is one without keys. The keys are in theirs' order, and those that only the writer has
// follow.
func (g merger) members(bases []*node, m, t *node, special func(key string) merge3) json.RawMessage {
	w := &writer{b: []byte{'{'}}
	bs := make([]*node, len(bases))
	each := func(key string, mine, theirs *node) {
		merge := g.value
		if f := special(key); f != nil {
			merge = f
		}
		for i, b := range bases {
			bs[i] = b.get(key)
		}
		if v := merge(bs, mine, theirs); v != nil {
			w.key(1, key)
			w.b = append(w.b, v...)
		}
	}
	for i, k := range t.keys {
		each(k, m.get(k), t.vals[i])
	}
	for i, k := range m.keys {
		if t.get(k) == nil {
			each(k, m.vals[i], nil)
		}
	}
	return append(w.b, '}')
}

// whether is the merge of whether a key is there, for a merged value that is empty: a list of drawings that
// nobody has stays absent, and one that the writer removed isn't back as an empty one.
func whether(bases []*node, mine, theirs *node) bool {
	if slices.ContainsFunc(bases, func(b *node) bool { return (b != nil) != (mine != nil) }) {
		return mine != nil
	}
	return theirs != nil
}

// opened is the merge of the time a layout was last opened, which never goes back: the later of the two. An
// edit that waited for the server can arrive long after the layout was opened elsewhere.
func (g merger) opened(bases []*node, mine, theirs *node) json.RawMessage {
	if mine != nil && theirs != nil && mine.kind == '0' && theirs.kind == '0' {
		x, okX := readFloat(mine.raw)
		y, okY := readFloat(theirs.raw)
		switch {
		case okX && okY && x > y:
			return mine.raw
		case okX && okY:
			return theirs.raw
		}
	}
	return g.value(bases, mine, theirs)
}

// working is a layout's working copy: its draft, or without one the fields that a draft is made of. A
// draft that isn't an object counts as none.
func working(layout *node) *node {
	if d := layout.get("draft"); d.object() {
		return d
	}
	w := &node{kind: '{'}
	for _, k := range draftFields {
		if v := layout.get(k); v != nil {
			w.keys, w.vals = append(w.keys, k), append(w.vals, v)
		}
	}
	return w
}

// draft is the merge of a layout's draft, nil for none. bs, m and t are the layouts, and saved is the
// merge of their other fields.
//
// The merged layout has a draft when both sides have one, and when one side has one that it started or
// changed: a draft that one side saved or discarded stays only if the other did something to it meanwhile,
// and is then that side's unsaved work. Its content is the merge of the working copies, the draft or, for a
// layout without one, the fields that a draft is made of.
//
// A draft of theirs alone that comes out as the merged saved copy has no unsaved work in it, and isn't
// kept: it is the writer's own earlier draft with its later edits put into it, by an older PATCH of the
// writer's that arrived after a newer one, or the draft that the writer has just saved. One that differs
// from the saved copy stays, whatever the writer's copy has: with autosave off an undo is kept in the
// draft, and without the draft what was undone would be shown again.
func (g merger) draft(bs []*node, m, t *node, saved json.RawMessage) json.RawMessage {
	object := func(layout *node) *node {
		if d := layout.get("draft"); d.object() {
			return d
		}
		return nil
	}
	mine, theirs := object(m), object(t)
	bases := make([]*node, len(bs))
	wbs := make([]*node, len(bs))
	for i, b := range bs {
		bases[i], wbs[i] = object(b), working(b)
	}
	if mine == nil && theirs == nil || mine == nil && !byTheirs(bases, theirs) || theirs == nil && !byMine(bases, mine) {
		return nil
	}
	out := g.layout(wbs, working(m), working(t), false)
	if mine == nil && sameNode(readNode(out), working(readNode(saved))) {
		return nil
	}
	return out
}

// symbols is value for a layout's drawings by symbol.
func (g merger) symbols(bases []*node, mine, theirs *node) json.RawMessage {
	if v, ok := g.within(bases, mine, theirs); ok {
		return v.text()
	}
	odd := func(n *node) bool { return n != nil && !n.object() }
	if odd(mine) || odd(theirs) || slices.ContainsFunc(bases, odd) {
		return g.value(bases, mine, theirs)
	}
	m, t := mine, theirs
	if m == nil {
		m = emptyObject
	}
	if t == nil {
		t = emptyObject
	}
	out := g.members(bases, m, t, func(string) merge3 { return g.list })
	if string(out) == "{}" && !whether(bases, mine, theirs) {
		return nil
	}
	return out
}

// panes is value for a layout's charts, by index (see MergeLayout).
func (g merger) panes(bases []*node, mine, theirs *node) json.RawMessage {
	if v, ok := g.within(bases, mine, theirs); ok {
		return v.text()
	}
	odd := func(n *node) bool { return n != nil && !n.list() }
	if odd(mine) || odd(theirs) || slices.ContainsFunc(bases, odd) {
		return g.value(bases, mine, theirs)
	}
	elems := func(n *node) []*node {
		if n == nil {
			return nil
		}
		return n.vals
	}
	m, t := elems(mine), elems(theirs)
	// at is chart i of each copy, nil for a copy that doesn't have it.
	bs := make([]*node, len(bases))
	at := func(i int) []*node {
		for k, b := range bases {
			bs[k] = nil
			if l := elems(b); i < len(l) {
				bs[k] = l[i]
			}
		}
		return bs
	}
	// The charts that both sides have, and beyond those up to the last one that a side added or changed.
	n := min(len(m), len(t))
	for i := len(m) - 1; i >= n; i-- {
		if byMine(at(i), m[i]) {
			n = i + 1
		}
	}
	for i := len(t) - 1; i >= n; i-- {
		if byTheirs(at(i), t[i]) {
			n = i + 1
		}
	}
	if n == 0 && !whether(bases, mine, theirs) {
		return nil
	}
	out := []byte{'['}
	for i := range n {
		if i > 0 {
			out = append(out, ',')
		}
		switch {
		case i < len(t) && i < len(m):
			out = append(out, g.pane(at(i), m[i], t[i])...)
		case i < len(t):
			out = append(out, t[i].raw...)
		default:
			out = append(out, m[i].raw...)
		}
	}
	return append(out, ']')
}

// pane is one chart's merge, field by field. A copy that doesn't have the chart counts as one without
// fields: both sides added it then.
func (g merger) pane(bases []*node, mine, theirs *node) json.RawMessage {
	if !mine.object() || !theirs.object() || slices.ContainsFunc(bases, func(b *node) bool { return b != nil && !b.object() }) {
		return g.value(bases, mine, theirs)
	}
	return g.members(bases, mine, theirs, func(key string) merge3 {
		if key == "drawings" {
			return g.list
		}
		return nil
	})
}

// A drawn is a list of drawings that each have an id of their own, by id.
type drawn struct {
	ids []string
	at  map[string]*node
}

// drawnOf is a list as a drawn. nil is a list that isn't there, which is an empty one. ok is false when n
// is no list, or has something without an id of its own: the apps write no such list, and one from a file
// edited by hand is merged by MergeDrawings, which matches such drawings by what they are.
func drawnOf(n *node) (d drawn, ok bool) {
	if n == nil {
		return d, true
	}
	if !n.list() {
		return d, false
	}
	d.ids, d.at = make([]string, len(n.vals)), make(map[string]*node, len(n.vals))
	for i, e := range n.vals {
		id := e.get("id")
		if id == nil || id.kind != '"' || len(id.raw) == 2 {
			return d, false
		}
		k := unquote(id.raw)
		if _, twice := d.at[k]; twice {
			return d, false
		}
		d.ids[i], d.at[k] = k, e
	}
	return d, true
}

// list is value for a list of drawings, which are merged drawing by drawing, as MergeDrawings merges them
// for one copy:
//
//   - A drawing that both sides have is theirs with what the writer changed in it, key by key (value). One
//     that no copy has was added on both sides, and is the writer's.
//   - One that the writer doesn't have is gone when a copy has it: the writer erased it. Else it was added
//     elsewhere.
//   - One that only the writer has is in the list when a copy doesn't have it, which is the writer adding
//     it, or when the writer changed it. Else it was erased elsewhere, and the writer did nothing to it.
//
// With several copies a drawing that one of them has and another doesn't, that the writer has and theirs
// doesn't, is back: the server can't tell a PATCH that added it and never arrived from one that arrived
// before the drawing was erased elsewhere.
//
// With under (see MergeLayoutsUnder) a drawing that the writer has and theirs doesn't is back only when a
// copy has it and a later copy doesn't. One that theirs has and the writer doesn't is gone when it is as a
// copy has it, and stays when it was changed elsewhere since.
//
// The order is theirs, and a drawing that only the writer has goes before the one it is in front of in the
// writer's list, or to the end.
func (g merger) list(bases []*node, mine, theirs *node) json.RawMessage {
	if v, ok := g.within(bases, mine, theirs); ok {
		return v.text()
	}
	m, okM := drawnOf(mine)
	t, okT := drawnOf(theirs)
	bs := make([]drawn, len(bases))
	ok := okM && okT
	for i, b := range bases {
		var okB bool
		bs[i], okB = drawnOf(b)
		ok = ok && okB
	}
	if !ok {
		return g.fold(bases, mine, theirs)
	}
	in := make([]*node, len(bases))
	// copies fills in with the drawing as each copy has it, and reports whether one has it and whether a
	// copy has it that a later one doesn't.
	copies := func(id string) (some, erased bool) {
		for i, b := range bs {
			in[i] = b.at[id]
			some = some || in[i] != nil
			erased = erased || in[i] == nil && some
		}
		return some, erased
	}
	kept := make(map[string][]byte, len(t.ids))
	for _, id := range t.ids {
		theirs := t.at[id]
		mine := m.at[id]
		some, _ := copies(id)
		switch {
		case mine == nil && !some:
			kept[id] = theirs.raw // added elsewhere
		case mine == nil && g.under && byTheirs(in, theirs):
			kept[id] = theirs.raw // changed elsewhere after the writer erased it
		case mine == nil:
		case !some && !g.under:
			kept[id] = mine.raw
		default:
			kept[id] = g.value(in, mine, theirs)
		}
	}
	// The writer's own, each before the next drawing of the writer's list that the merged list has.
	before, next := map[string][][]byte{}, ""
	var last [][]byte
	for i := len(m.ids) - 1; i >= 0; i-- {
		id := m.ids[i]
		if _, ok := kept[id]; ok {
			next = id
			continue
		}
		if t.at[id] != nil {
			continue // the writer has it, theirs has it, and the merged list doesn't: not reached
		}
		some, erased := copies(id)
		switch {
		case g.under && some && !erased:
			continue // erased elsewhere after both PATCHes
		case !g.under && some && !slices.Contains(in, nil) && !byMine(in, m.at[id]):
			continue // erased elsewhere, and the writer did nothing to it
		}
		if next == "" {
			last = append(last, m.at[id].raw)
		} else {
			before[next] = append(before[next], m.at[id].raw)
		}
	}
	out, n := []byte{'['}, 0
	add := func(text []byte) {
		if n++; n > 1 {
			out = append(out, ',')
		}
		out = append(out, text...)
	}
	for _, id := range t.ids {
		text, ok := kept[id]
		if !ok {
			continue
		}
		for _, own := range slices.Backward(before[id]) {
			add(own)
		}
		add(text)
	}
	for _, own := range slices.Backward(last) {
		add(own)
	}
	if n == 0 && !whether(bases, mine, theirs) {
		return nil
	}
	return append(out, ']')
}

// fold is list for lists with drawings that have no id of their own: what the writer did to the list since
// each copy is put over theirs, one copy after the other (MergeDrawings). It knows no under.
func (g merger) fold(bases []*node, mine, theirs *node) json.RawMessage {
	text := func(n *node) json.RawMessage {
		if n == nil {
			return json.RawMessage("[]")
		}
		return n.raw
	}
	out := text(theirs)
	for _, base := range bases {
		next, ok := MergeDrawings(text(base), text(mine), out)
		if !ok {
			return g.value(bases, mine, theirs)
		}
		out = next
	}
	if string(out) == "[]" && !whether(bases, mine, theirs) {
		return nil
	}
	return out
}
