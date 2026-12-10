package state

import "encoding/json"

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
