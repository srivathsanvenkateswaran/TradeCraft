package state

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

// DrawingJSON is d as state.json has it. The only error is a raw value that isn't JSON.
func DrawingJSON(d Drawing) (json.RawMessage, error) {
	w := &writer{}
	drawingCodec.write(w, d)
	return w.b, w.err
}

// ChangeDrawing does to cur what turned from into to, key by key, and returns how many keys it set or
// removed. cur may have been edited elsewhere since it was from: a key that from and to have alike stays
// as cur has it, with every key the edit didn't know. A key that the edit changed gets to's value where cur
// still has from's. Where cur has another value by now, the edit and the one from elsewhere are about the
// same thing: with force to's value is put over it, and without it cur's stays. A value that is an object
// in all three, as the style is, counts key by key in the same way. The only error is a raw value that isn't
// JSON, and cur comes back as it is then.
func ChangeDrawing(cur, from, to Drawing, force bool) (Drawing, int, error) {
	var texts [3]json.RawMessage
	for i, d := range []Drawing{cur, from, to} {
		var err error
		if texts[i], err = DrawingJSON(d); err != nil {
			return cur, 0, err
		}
	}
	out, n := changeValue(texts[0], texts[1], texts[2], force)
	if n == 0 {
		return cur, 0, nil
	}
	d, _ := drawingCodec.read(out)
	return d, n, nil
}

// changeValue is ChangeDrawing for one value, where nil is a key that isn't there.
func changeValue(cur, from, to json.RawMessage, force bool) (json.RawMessage, int) {
	alike := func(a, b json.RawMessage) bool {
		if a == nil || b == nil {
			return a == nil && b == nil
		}
		return sameValue(a, b)
	}
	switch {
	case alike(from, to), alike(cur, to):
		return cur, 0
	case alike(cur, from):
		return to, 1
	}
	c, isC := members(cur)
	f, isF := members(from)
	t, isT := members(to)
	if !isC || !isF || !isT {
		if force {
			return to, 1
		}
		return cur, 0
	}
	value := func(ms []member, key string) json.RawMessage {
		for _, m := range ms {
			if m.key == key {
				return m.value
			}
		}
		return nil
	}
	w := &writer{b: []byte{'{'}}
	n := 0
	each := func(key string) {
		v, k := changeValue(value(c, key), value(f, key), value(t, key), force)
		n += k
		if v != nil {
			w.key(1, key)
			w.raw(v)
		}
	}
	for _, m := range c {
		each(m.key)
	}
	for _, m := range t {
		if value(c, m.key) == nil {
			each(m.key)
		}
	}
	w.b = append(w.b, '}')
	return w.b, n
}

// MergeDrawings is one symbol's list for a page that changed it from sent to mine and hasn't sent that yet,
// while the server's list became theirs: theirs, with what the page did to it, drawing by drawing. The
// three are the lists' JSON. ok is false when one of them isn't a list, and nothing can be merged.
//
// The drawings are matched by id; one without an id of its own, which has none or that of a drawing before
// it, by what it is, and one of those that the page edited by its place (pairEdits). A drawing that only one side changed, added or removed is as that side has it. One that
// both changed has the page's change put over theirs key by key (ChangeDrawing): the page's edit is the later
// one, and what it didn't touch of the drawing stays. One that the page changed and that is gone from theirs
// is back as the page has it, for the same reason, and because the page's user is looking at it. The order
// is theirs, and a drawing that only the page has goes before the one it is in front of in the page's list,
// or to the end.
func MergeDrawings(sent, mine, theirs json.RawMessage) (merged json.RawMessage, ok bool) {
	lists := listCodec(drawingCodec)
	var ds [3][]Drawing
	var keys [3][]string
	var at [3]map[string]int
	for i, text := range []json.RawMessage{sent, mine, theirs} {
		if ds[i], ok = lists.read(text); !ok {
			return nil, false
		}
		if keys[i], ok = drawingKeys(ds[i]); !ok {
			return nil, false
		}
	}
	const was, page, server = 0, 1, 2
	pairEdits(&keys)
	for i := range keys {
		at[i] = make(map[string]int, len(keys[i]))
		for j, k := range keys[i] {
			at[i][k] = j
		}
	}
	var out []Drawing
	var outKeys []string
	for j, k := range keys[server] {
		s, known := at[was][k]
		m, have := at[page][k]
		d := ds[server][j]
		switch {
		case known && !have:
			continue // the page removed it
		case known:
			d, _, _ = ChangeDrawing(d, ds[was][s], ds[page][m], true) // no error: the three were read from JSON
		case have:
			d = ds[page][m] // added on both sides
		}
		out, outKeys = append(out, d), append(outKeys, k)
	}
	// The page's own, each before the next drawing of the page's list that the merged list has. They are
	// collected from the end of the page's list, so that the list is put together once.
	kept := make(map[string]bool, len(outKeys))
	for _, k := range outKeys {
		kept[k] = true
	}
	before, next := map[string][]Drawing{}, ""
	var last []Drawing
	for i := len(keys[page]) - 1; i >= 0; i-- {
		k := keys[page][i]
		if kept[k] {
			next = k
			continue
		}
		if _, there := at[server][k]; there {
			continue
		}
		if s, known := at[was][k]; known && sameDrawing(ds[was][s], ds[page][i]) {
			continue // removed elsewhere, and the page did nothing to it
		}
		if next == "" {
			last = append(last, ds[page][i])
		} else {
			before[next] = append(before[next], ds[page][i])
		}
	}
	if len(before)+len(last) > 0 {
		theirs, theirKeys := out, outKeys
		out = make([]Drawing, 0, len(theirs)+len(last))
		for j, d := range theirs {
			for _, own := range slices.Backward(before[theirKeys[j]]) {
				out = append(out, own)
			}
			out = append(out, d)
		}
		for _, own := range slices.Backward(last) {
			out = append(out, own)
		}
	}
	if out == nil {
		out = []Drawing{}
	}
	w := &writer{}
	lists.write(w, out)
	return w.b, w.err == nil
}

// pairEdits gives one key to the copies of a drawing without an id of its own that the page has edited: the
// one at a place of sent and the one at the same place of mine, when neither is in the other list as it is.
// Without that the edit would be one drawing removed and another added, and the same drawing edited
// elsewhere too would be in the merged list twice. In theirs it is the drawing written as sent has it, or
// else the one at the same place that neither sent nor mine has, which is that drawing as edited there.
func pairEdits(keys *[3][]string) {
	sent, mine, theirs := keys[0], keys[1], keys[2]
	own := func(k string) bool { return strings.HasPrefix(k, "is:") }
	for i := 0; i < len(sent) && i < len(mine); i++ {
		s, m := sent[i], mine[i]
		if !own(s) || !own(m) || kindOf(s) != kindOf(m) || slices.Contains(mine, s) || slices.Contains(sent, m) {
			continue
		}
		pair := "pair:" + strconv.Itoa(i)
		if j := slices.Index(theirs, s); j >= 0 {
			theirs[j] = pair
		} else if i < len(theirs) && own(theirs[i]) && kindOf(theirs[i]) == kindOf(s) &&
			!slices.Contains(sent, theirs[i]) && !slices.Contains(mine, theirs[i]) {
			theirs[i] = pair
		}
		sent[i], mine[i] = pair, pair
	}
}

// kindOf is the type of the drawing an "is:" key of drawingKeys writes out, so that a drawing of one type is
// never taken for an edit of one of another type at the same place.
func kindOf(key string) string {
	_, text, _ := strings.Cut(strings.TrimPrefix(key, "is:"), ":")
	var d struct {
		Type string `json:"type"`
	}
	if json.Unmarshal([]byte(text), &d) != nil {
		return ""
	}
	return d.Type
}

// drawingKeys names each drawing of a list for matching it with another list's: its id, or what it is for
// one without an id or with the id of a drawing before it, the second of two alike counted as the second.
// It is false when a drawing can't be written.
func drawingKeys(list []Drawing) ([]string, bool) {
	out := make([]string, len(list))
	ids := make(map[string]bool, len(list))
	alike := make(map[string]int, len(list))
	for i, d := range list {
		if d.ID != nil && *d.ID != "" && !ids[*d.ID] {
			ids[*d.ID] = true
			out[i] = "id:" + *d.ID
			continue
		}
		text, err := DrawingJSON(d)
		if err != nil {
			return nil, false
		}
		out[i] = "is:" + strconv.Itoa(alike[string(text)]) + ":" + string(text)
		alike[string(text)]++
	}
	return out, true
}

// sameDrawing is whether a and b are written the same.
func sameDrawing(a, b Drawing) bool {
	x, errA := DrawingJSON(a)
	y, errB := DrawingJSON(b)
	return errA == nil && errB == nil && bytes.Equal(x, y)
}
