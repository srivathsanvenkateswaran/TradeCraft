package state

import (
	"bytes"
	"encoding/json"
)

// A node is a JSON value that was read once, with the values in it: a merge compares and takes apart the
// same value at every level of it, and reading the text again each time costs the square of its depth.
// raw is the value's text without the space around it, a part of the text that was read.
type node struct {
	raw  json.RawMessage
	kind byte // '{', '[', '"', '0' for a number, or 'l' for true, false and null
	// An object's keys in order, and its values. Of two members with the same key it has the last value in
	// the first one's place, as members and JSON.parse have. at has the place of each key of a wide object.
	keys []string
	vals []*node // or a list's elements
	at   map[string]int
}

// wide is from how many keys on an object's are looked up in a map.
const wide = 12

// readNode reads v. nil when v isn't valid JSON, which no caller gives it, or is nil.
func readNode(v json.RawMessage) *node {
	p := nodeReader{text: v}
	n := p.value()
	p.space()
	if n == nil || p.bad || p.i != len(p.text) {
		return nil
	}
	return n
}

type nodeReader struct {
	text []byte
	i    int
	bad  bool
}

func (p *nodeReader) space() {
	for p.i < len(p.text) {
		switch p.text[p.i] {
		case ' ', '\t', '\n', '\r':
			p.i++
		default:
			return
		}
	}
}

// fail marks the text as not JSON.
func (p *nodeReader) fail() *node {
	p.bad = true
	return nil
}

// string is the text of the string that starts here, with its quotes.
func (p *nodeReader) string() []byte {
	from := p.i
	for p.i++; p.i < len(p.text); p.i++ {
		switch p.text[p.i] {
		case '\\':
			p.i++
		case '"':
			p.i++
			return p.text[from:p.i]
		}
	}
	p.bad = true
	return nil
}

func (p *nodeReader) value() *node {
	p.space()
	if p.bad || p.i >= len(p.text) {
		return p.fail()
	}
	from := p.i
	switch c := p.text[p.i]; {
	case c == '{':
		n := &node{kind: '{'}
		p.i++
		for first := true; ; first = false {
			p.space()
			if p.i < len(p.text) && p.text[p.i] == '}' && first {
				break
			}
			if p.i >= len(p.text) || p.text[p.i] != '"' {
				return p.fail()
			}
			text := p.string()
			p.space()
			if p.bad || p.i >= len(p.text) || p.text[p.i] != ':' {
				return p.fail()
			}
			p.i++
			val := p.value()
			if val == nil {
				return nil
			}
			key := unquote(text)
			if i, twice := n.find(key); twice {
				n.vals[i] = val
			} else {
				n.keys, n.vals = append(n.keys, key), append(n.vals, val)
				if n.at != nil {
					n.at[key] = len(n.keys) - 1
				} else if len(n.keys) == wide {
					n.at = make(map[string]int, 2*wide)
					for i, k := range n.keys {
						n.at[k] = i
					}
				}
			}
			p.space()
			if p.i < len(p.text) && p.text[p.i] == ',' {
				p.i++
				continue
			}
			break
		}
		if p.i >= len(p.text) || p.text[p.i] != '}' {
			return p.fail()
		}
		p.i++
		n.raw = p.text[from:p.i]
		return n
	case c == '[':
		n := &node{kind: '['}
		p.i++
		for first := true; ; first = false {
			p.space()
			if p.i < len(p.text) && p.text[p.i] == ']' && first {
				break
			}
			val := p.value()
			if val == nil {
				return nil
			}
			n.vals = append(n.vals, val)
			p.space()
			if p.i < len(p.text) && p.text[p.i] == ',' {
				p.i++
				continue
			}
			break
		}
		if p.i >= len(p.text) || p.text[p.i] != ']' {
			return p.fail()
		}
		p.i++
		n.raw = p.text[from:p.i]
		return n
	case c == '"':
		text := p.string()
		if p.bad {
			return nil
		}
		return &node{kind: '"', raw: text}
	default:
		for p.i < len(p.text) {
			switch p.text[p.i] {
			case ' ', '\t', '\n', '\r', ',', ']', '}':
			default:
				p.i++
				continue
			}
			break
		}
		if p.i == from {
			return p.fail()
		}
		kind := byte('l')
		if c == '-' || c >= '0' && c <= '9' {
			kind = '0'
		}
		return &node{kind: kind, raw: p.text[from:p.i]}
	}
}

// find is the place of an object's key.
func (n *node) find(key string) (int, bool) {
	if n.at != nil {
		i, ok := n.at[key]
		return i, ok
	}
	for i, k := range n.keys {
		if k == key {
			return i, true
		}
	}
	return 0, false
}

// get is the value of an object's key, nil when n is nil, no object or doesn't have the key.
func (n *node) get(key string) *node {
	if n == nil || n.kind != '{' {
		return nil
	}
	if i, ok := n.find(key); ok {
		return n.vals[i]
	}
	return nil
}

// object is whether n is one.
func (n *node) object() bool { return n != nil && n.kind == '{' }

// list is whether n is one.
func (n *node) list() bool { return n != nil && n.kind == '[' }

// text is the value's JSON, nil for no value.
func (n *node) text() json.RawMessage {
	if n == nil {
		return nil
	}
	return n.raw
}

// sameNode is sameValue for values that were read: whether a and b are the same value, where the order
// of an object's keys doesn't count and numbers are compared as the float64 they are in the browser. nil
// is a value that isn't there, and the same only as another one that isn't.
func sameNode(a, b *node) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if a.kind != b.kind {
		return false
	}
	if len(a.raw) > 0 && len(a.raw) == len(b.raw) && bytes.Equal(a.raw, b.raw) {
		return true
	}
	switch a.kind {
	case '{':
		if len(a.keys) != len(b.keys) {
			return false
		}
		for i, k := range a.keys {
			j, ok := b.find(k)
			if !ok || !sameNode(a.vals[i], b.vals[j]) {
				return false
			}
		}
		return true
	case '[':
		if len(a.vals) != len(b.vals) {
			return false
		}
		for i := range a.vals {
			if !sameNode(a.vals[i], b.vals[i]) {
				return false
			}
		}
		return true
	case '"':
		return unquote(a.raw) == unquote(b.raw)
	case '0':
		x, okX := readFloat(a.raw)
		y, okY := readFloat(b.raw)
		return okX && okY && x == y // not a number too big for a float64, which is the same only as its own text
	}
	return false
}
