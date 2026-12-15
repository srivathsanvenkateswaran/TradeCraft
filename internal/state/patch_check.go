package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
)

// MaxPatchBytes is the largest body that PATCH /api/state reads.
const MaxPatchBytes = 20e6

// checkPatch is an error with ErrBadPatch when one of the keys that say what changed doesn't hold what it
// is for. Such a patch is refused whole. Read as far as it goes, it would do something else than its sender
// meant and answer ok: a layout whose copies can't be read would replace the stored one, with all that was
// done to it elsewhere.
//
//   - "settingsChanged" is an object.
//   - "panesChanged" is an object whose keys are indexes, written as a number without sign or leading zero,
//     and whose values are objects.
//   - "layoutsFrom" is an object of lists, each of objects and nulls. A layout that the patch has for one of
//     its ids is an object, or null to remove it. A part of a copy's list of drawings that is given as a part
//     of the layout's list (see PackLayout) is one that the layout's list has.
func checkPatch(patch map[string]json.RawMessage) error { return checkPatchWithin(patch, new(int)) }

// checkPatchWithin is checkPatch for one of the bodies of a patch. unpacked counts what the copies of all
// of them stand for (see countCopy).
func checkPatchWithin(patch map[string]json.RawMessage, unpacked *int) error {
	bad := func(format string, a ...any) error {
		return fmt.Errorf("%w: "+format, append([]any{ErrBadPatch}, a...)...)
	}
	if v, ok := patch[keySettingsChanged]; ok && !readNode(v).object() {
		return bad("%q isn't an object", keySettingsChanged)
	}
	if v, ok := patch[keySettingsKeysChanged]; ok {
		n := readNode(v)
		if !n.object() || slices.ContainsFunc(n.vals, func(m *node) bool { return !m.object() }) {
			return bad("%q isn't an object of objects", keySettingsKeysChanged)
		}
	}
	if v, ok := patch[keyListsChanged]; ok {
		if why := checkLists(v); why != "" {
			return bad("%q %s", keyListsChanged, why)
		}
	}
	if v, ok := patch[keyPanesChanged]; ok {
		n := readNode(v)
		if !n.object() {
			return bad("%q isn't an object", keyPanesChanged)
		}
		for i, k := range n.keys {
			if _, ok := paneIndex(k); !ok {
				return bad("%q has %q, which is no chart's index", keyPanesChanged, k)
			}
			if !n.vals[i].object() {
				return bad("%q has no object of fields for chart %s", keyPanesChanged, k)
			}
		}
	}
	if v, ok := patch["layouts"]; ok && len(v) > 0 && !readNode(v).object() && string(bytes.TrimSpace(v)) != "null" {
		return bad("%q is neither an object nor null", "layouts")
	}
	v, ok := patch[keyLayoutsFrom]
	if !ok {
		return nil
	}
	from := readNode(v)
	if !from.object() {
		return bad("%q isn't an object", keyLayoutsFrom)
	}
	layouts := readNode(patch["layouts"])
	for i, id := range from.keys {
		copies := from.vals[i]
		if !copies.list() || len(copies.vals) != 1 {
			return bad("%q doesn't have the one copy that layout %q is an edit of", keyLayoutsFrom, id)
		}
		mine := layouts.get(id)
		if mine != nil && !mine.object() && string(mine.raw) != "null" {
			return bad("layout %q comes with the copies it is an edit of, and isn't an object", id)
		}
		for _, c := range copies.vals {
			if !c.object() && string(c.raw) != "null" {
				return bad("%q has a copy of layout %q that is neither an object nor null", keyLayoutsFrom, id)
			}
			if c.object() && mine.object() {
				if err := countCopy(c, mine, unpacked); err != nil {
					return bad("a copy of layout %q: %v", id, err)
				}
			}
		}
	}
	return nil
}

// paneIndex is the index that a key of "panesChanged" names.
func paneIndex(key string) (int, bool) {
	i, err := strconv.Atoi(key)
	return i, err == nil && i >= 0 && strconv.Itoa(i) == key
}

// stalePanes reports whether "panesChanged" names a chart that a list of count charts doesn't have and
// that it can't add: one beyond the chart after the last, or that one without a symbol. Its sender's copy
// of the charts is older than a change that left fewer of them. A few fields of a chart that is gone make
// no chart, and an edit that goes nowhere isn't answered with ok.
func stalePanes(count int, changed json.RawMessage) bool {
	n := readNode(changed)
	if !n.object() {
		return false
	}
	var added []int
	for _, k := range n.keys {
		if i, ok := paneIndex(k); ok && i >= count {
			added = append(added, i)
		}
	}
	slices.Sort(added)
	for _, i := range added {
		symbol := n.get(strconv.Itoa(i)).get("symbol")
		if i != count || symbol == nil || symbol.kind != '"' || len(symbol.raw) == 2 {
			return true
		}
		count++
	}
	return false
}

// ---------- a layout and its copies, as they are sent ----------

// sameKey is the key of the object that stands, in a copy's list of drawings, for a run of the drawings of
// the layout's own list in the same place: {"same":[from,count]}.
const sameKey = "same"

// PackLayout is a layout and the copies it is an edit of as a PATCH has them, under "layouts" and in
// "layoutsFrom", without most of what they have in common. A layout's drawings are nearly all of its
// bytes, and a copy differs from the layout in a field or a drawing: whole, each copy would double a body
// that a page may have to send while it is being closed, when the browser takes no more than 64 KiB.
//
//   - A field that the layout and every copy have alike is left out of all of them, and so is a symbol's
//     list under "drawings". The merge takes a field that neither the layout nor a copy has for one that
//     the sender didn't change, and leaves it as it is stored (MergeLayouts). While the layout or a copy has
//     a draft, the fields that a draft is made of all stay: a draft is merged as the working copy, with the
//     layout's own fields where there is none.
//   - In a copy's list of drawings, of a chart or of a symbol, in the layout or its draft, a run of drawings
//     that the layout's list in the same place has too is written {"same":[from,count]}: count drawings of
//     that list, from index from on. The server puts them back before it merges.
//
// With null among the copies, for a layout that its sender made, nothing is left out. Whatever isn't an
// object comes back as it is.
func PackLayout(layout json.RawMessage, copies []json.RawMessage) (json.RawMessage, []json.RawMessage) {
	m := readNode(layout)
	cs := make([]*node, len(copies))
	all := []*node{m}
	for i, c := range copies {
		cs[i] = readNode(c)
		if string(c) == "null" {
			all = nil // made by the sender: nothing is the same in all
		}
		if !cs[i].object() && string(c) != "null" {
			return layout, copies
		}
		if all != nil {
			all = append(all, cs[i])
		}
	}
	if !m.object() || len(copies) == 0 {
		return layout, copies
	}
	sameIn := func(key string, of func(*node) *node) bool {
		for _, c := range all[1:] {
			if !sameNode(of(c).get(key), of(m).get(key)) {
				return false
			}
		}
		return true
	}
	self := func(n *node) *node { return n }
	drawings := func(n *node) *node { return n.get("drawings") }
	drop, symbols := map[string]bool{}, map[string]bool{}
	if all != nil {
		drafts := slices.ContainsFunc(all, func(n *node) bool { return n.get("draft") != nil })
		for _, c := range all {
			for _, k := range c.keys {
				if k != "draft" && !(drafts && slices.Contains(draftFields, k)) && !drop[k] && sameIn(k, self) {
					drop[k] = true
				}
			}
		}
		byKey := !drafts && !drop["drawings"] && !slices.ContainsFunc(all, func(n *node) bool { d := drawings(n); return d != nil && !d.object() })
		for _, c := range all {
			if d := drawings(c); byKey && d != nil {
				for _, s := range d.keys {
					if !symbols[s] && sameIn(s, drawings) {
						symbols[s] = true
					}
				}
			}
		}
	}
	// less is a layout without what is left out.
	less := func(n *node) *node {
		if len(drop)+len(symbols) == 0 {
			return n
		}
		out := &node{kind: '{'}
		for i, k := range n.keys {
			v := n.vals[i]
			switch {
			case drop[k]:
				continue
			case k == "drawings" && v.object() && len(symbols) > 0:
				d := &node{kind: '{'}
				for j, s := range v.keys {
					if !symbols[s] {
						d.keys, d.vals = append(d.keys, s), append(d.vals, v.vals[j])
					}
				}
				d.raw = writeNode(d)
				v = d
			}
			out.keys, out.vals = append(out.keys, k), append(out.vals, v)
		}
		out.raw = writeNode(out)
		return out
	}
	mine := less(m)
	out := make([]json.RawMessage, len(copies))
	for i, c := range cs {
		if !c.object() {
			out[i] = copies[i]
			continue
		}
		out[i] = mapLists(less(c), mine, packList)
	}
	return mine.raw, out
}

// writeNode is the JSON of an object or a list that was put together from values that were read.
func writeNode(n *node) json.RawMessage {
	if n.kind == '[' {
		b := []byte{'['}
		for i, v := range n.vals {
			if i > 0 {
				b = append(b, ',')
			}
			b = append(b, v.raw...)
		}
		return append(b, ']')
	}
	w := &writer{b: []byte{'{'}}
	for i, k := range n.keys {
		w.key(1, k)
		w.b = append(w.b, n.vals[i].raw...)
	}
	return append(w.b, '}')
}

// mapLists is a copy of a layout with each of its lists of drawings as f makes it from that list and the
// list that the layout has in the same place, nil where it has none: a chart's own by the chart's index, a
// symbol's by the symbol, and the same in the draft. f gives nil for a list that stays as it is.
func mapLists(c, mine *node, f func(list, mine *node) json.RawMessage) json.RawMessage {
	if !c.object() {
		return c.text()
	}
	changed := false
	// with is n with the value of key replaced by text, when that isn't nil.
	with := func(n *node, key string, text json.RawMessage) *node {
		i, ok := n.find(key)
		if !ok || text == nil {
			return n
		}
		changed = true
		out := &node{kind: n.kind, keys: n.keys, vals: slices.Clone(n.vals)}
		out.vals[i] = &node{kind: n.vals[i].kind, raw: text}
		out.raw = writeNode(out)
		return out
	}
	lists := func(c, mine *node) *node {
		if panes := c.get("panes"); panes.list() {
			theirs := mine.get("panes")
			list := &node{kind: '[', vals: slices.Clone(panes.vals)}
			some := false
			for i, p := range panes.vals {
				d := p.get("drawings")
				if !p.object() || !d.list() {
					continue
				}
				var in *node
				if theirs.list() && i < len(theirs.vals) {
					in = theirs.vals[i].get("drawings")
				}
				if text := f(d, in); text != nil {
					was := changed
					list.vals[i] = with(p, "drawings", text)
					changed, some = was, true
				}
			}
			if some {
				c = with(c, "panes", writeNode(list))
			}
		}
		if by := c.get("drawings"); by.object() {
			theirs := mine.get("drawings")
			// The object is written once, with all its lists: a copy may have thousands of symbols, and
			// writing it again for each of them takes the square of that.
			var vals []*node
			for i, s := range by.keys {
				if d := by.vals[i]; d.list() {
					if text := f(d, theirs.get(s)); text != nil {
						if vals == nil {
							vals = slices.Clone(by.vals)
						}
						vals[i] = &node{kind: d.kind, raw: text}
					}
				}
			}
			if vals != nil {
				c = with(c, "drawings", writeNode(&node{kind: by.kind, keys: by.keys, vals: vals}))
			}
		}
		return c
	}
	out := lists(c, mine)
	if d := c.get("draft"); d.object() {
		if draft := lists(d, mine.get("draft")); draft != d {
			out = with(out, "draft", draft.raw)
		}
	}
	if !changed {
		return c.raw
	}
	return out.raw
}

// packList is a copy's list of drawings with the runs that mine has too written as {"same":[from,count]},
// nil when there are none or when the list has something that could be read as one.
func packList(list, mine *node) json.RawMessage {
	if !mine.list() || len(mine.vals) == 0 || len(list.vals) == 0 || bytes.Contains(list.raw, []byte(`"`+sameKey+`"`)) || bytes.Contains(mine.raw, []byte(`"`+sameKey+`"`)) {
		return nil
	}
	at := make(map[string]int, len(mine.vals))
	for i := len(mine.vals) - 1; i >= 0; i-- {
		at[string(mine.vals[i].raw)] = i
	}
	out, some := []byte{'['}, false
	for j := 0; j < len(list.vals); {
		if j > 0 {
			out = append(out, ',')
		}
		from, ok := at[string(list.vals[j].raw)]
		n, size := 0, 0
		for ok && j+n < len(list.vals) && from+n < len(mine.vals) && bytes.Equal(list.vals[j+n].raw, mine.vals[from+n].raw) {
			size += len(list.vals[j+n].raw)
			n++
		}
		if size < 32 { // no shorter than what stands for it
			out = append(out, list.vals[j].raw...)
			j++
			continue
		}
		out = fmt.Appendf(out, `{"%s":[%d,%d]}`, sameKey, from, n)
		j += n
		some = true
	}
	if !some {
		return nil
	}
	return append(out, ']')
}

// countCopy is unpackCopy's error, without the copy: for a run that the layout's list doesn't have, and for
// runs that come to too much. What they come to is counted before anything is copied, since a small copy
// can name the layout's whole list thousands of times, and it is counted over all the copies that came
// together: unpacked is the bytes that the runs of the ones before this came to, and gets this one's. All
// the copies of a patch, in every body under its "after" too, may stand for no more than a patch may have
// (MaxPatchBytes). Each alone within that limit, eight bodies with a few layouts each would still come to
// gigabytes.
func countCopy(c, mine *node, unpacked *int) error {
	if !bytes.Contains(c.raw, []byte(`"`+sameKey+`"`)) {
		return nil
	}
	var bad error
	mapLists(c, mine, func(list, mine *node) json.RawMessage {
		for _, e := range list.vals {
			from, n, ok := sameRun(e)
			if !ok || bad != nil {
				continue
			}
			if !mine.list() || runOutside(from, n, len(mine.vals)) {
				bad = fmt.Errorf("%s names drawings that the layout's list doesn't have", e.raw)
				return nil
			}
			for _, d := range mine.vals[from : from+n] {
				if *unpacked += len(d.raw) + 1; *unpacked > MaxPatchBytes {
					bad = errors.New("the drawings of the patch's copies come to more than a patch may have")
					return nil
				}
			}
		}
		return nil
	})
	return bad
}

// unpackCopy is a copy of a layout as its sender had it: with the drawings that PackLayout wrote as runs of
// the layout's own lists. The error is for a run that the layout's list doesn't have.
func unpackCopy(c, mine *node) (json.RawMessage, error) {
	if !bytes.Contains(c.raw, []byte(`"`+sameKey+`"`)) {
		return c.raw, nil
	}
	if err := countCopy(c, mine, new(int)); err != nil {
		return nil, err
	}
	var bad error
	out := mapLists(c, mine, func(list, mine *node) json.RawMessage {
		text, some := []byte{'['}, false
		for i, e := range list.vals {
			if i > 0 {
				text = append(text, ',')
			}
			from, n, ok := sameRun(e)
			if !ok {
				text = append(text, e.raw...)
				continue
			}
			some = true
			if !mine.list() || runOutside(from, n, len(mine.vals)) {
				if bad == nil {
					bad = fmt.Errorf("%s names drawings that the layout's list doesn't have", e.raw)
				}
				return nil
			}
			for k, d := range mine.vals[from : from+n] {
				if k > 0 {
					text = append(text, ',')
				}
				text = append(text, d.raw...)
			}
		}
		if !some {
			return nil
		}
		return append(text, ']')
	})
	return out, bad
}

// runOutside reports whether a run of n from index from goes beyond a list of this length. The two come
// from a patch's body and aren't added: on a 32-bit build their sum can wrap to a negative number, which
// is beyond nothing. None of the three is negative.
func runOutside[T int | int32](from, n, length T) bool {
	return from > length || n > length-from
}

// sameRun reads {"same":[from,count]}.
func sameRun(e *node) (from, n int, ok bool) {
	if !e.object() || len(e.keys) != 1 || e.keys[0] != sameKey || !e.vals[0].list() || len(e.vals[0].vals) != 2 {
		return 0, 0, false
	}
	from, okFrom := intCodec.read(e.vals[0].vals[0].raw)
	n, okN := intCodec.read(e.vals[0].vals[1].raw)
	if !okFrom || !okN || from < 0 || n < 1 || n > 1<<30 || from > 1<<30 {
		return 0, 0, false
	}
	return from, n, true
}
