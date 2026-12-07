package state

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"tradecraft/internal/jsonx"
)

// A codec reads and writes one kind of JSON value. read gets valid JSON and reports false when the
// value is of another kind or can't be held without changing it; the caller then keeps the raw JSON.
// write appends to b.
type codec[T any] struct {
	read  func(v json.RawMessage) (T, bool)
	write func(b []byte, v T) ([]byte, error)
}

// A field ties a key of an object to a field of its struct.
type field struct {
	key string
	// read fills the struct's field. When it reports false the field is nil.
	read func(v json.RawMessage) bool
	// write appends the value. It is nil when the struct's field is.
	write func(b []byte) ([]byte, error)
}

// A record is a struct for a JSON object. fields is its typed keys, in the order they are written, and
// its Extra.
type record interface {
	fields() ([]field, *map[string]json.RawMessage)
}

func optional[T any](key string, p **T, c codec[T]) field {
	f := field{key: key, read: func(v json.RawMessage) bool {
		*p = nil
		x, ok := c.read(v)
		if ok {
			*p = &x
		}
		return ok
	}}
	if *p != nil {
		f.write = func(b []byte) ([]byte, error) { return c.write(b, **p) }
	}
	return f
}

func array[T any](key string, p *[]T, elem codec[T]) field {
	c := listCodec(elem)
	f := field{key: key, read: func(v json.RawMessage) bool {
		var ok bool
		*p, ok = c.read(v)
		return ok
	}}
	if *p != nil {
		f.write = func(b []byte) ([]byte, error) { return c.write(b, *p) }
	}
	return f
}

// raw is a key whose value is kept as it is, null included.
func raw(key string, p *json.RawMessage) field {
	f := field{key: key, read: func(v json.RawMessage) bool {
		*p = v
		return v != nil
	}}
	if *p != nil {
		f.write = func(b []byte) ([]byte, error) { return appendRaw(b, *p) }
	}
	return f
}

// ---------- objects ----------

type member struct {
	key   string
	value json.RawMessage
}

// members is what a JSON object holds, in order. Of two members with the same key it has the last
// value in the first one's place, as JSON.parse does. exact is false when a key isn't text that a Go
// string can hold. ok is false when v isn't an object.
func members(v json.RawMessage) (ms []member, exact, ok bool) {
	dec := json.NewDecoder(bytes.NewReader(v))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, false, false
	}
	exact = true
	at := map[string]int{}
	for dec.More() {
		from := dec.InputOffset()
		t, err := dec.Token()
		key, isKey := t.(string)
		if err != nil || !isKey {
			return nil, false, false
		}
		exact = exact && exactString(v[from:dec.InputOffset()])
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return nil, false, false
		}
		if i, twice := at[key]; twice {
			ms[i].value = val
			continue
		}
		at[key] = len(ms)
		ms = append(ms, member{key, val})
	}
	return ms, exact, true
}

// readMembers fills r. A member without a field, or whose value doesn't fit its field, goes to Extra.
func readMembers(r record, ms []member) {
	fields, extra := r.fields()
	for _, m := range ms {
		setMember(fields, extra, m.key, m.value)
	}
}

// setMember gives key the value v, which is nil to remove it.
func setMember(fields []field, extra *map[string]json.RawMessage, key string, v json.RawMessage) {
	delete(*extra, key)
	if i := slices.IndexFunc(fields, func(f field) bool { return f.key == key }); i >= 0 && fields[i].read(v) {
		return
	}
	if v == nil {
		return
	}
	if *extra == nil {
		*extra = map[string]json.RawMessage{}
	}
	(*extra)[key] = v
}

// eachMember calls fn for every key that r has: the typed ones in the struct's order, then those of
// Extra, sorted.
func eachMember(r record, fn func(key string, write func([]byte) ([]byte, error)) error) error {
	fields, extra := r.fields()
	typed := map[string]bool{}
	for _, f := range fields {
		if f.write == nil {
			continue
		}
		if len(*extra) > 0 {
			typed[f.key] = true
		}
		if err := fn(f.key, f.write); err != nil {
			return fmt.Errorf("%s: %w", f.key, err)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(*extra)) {
		v := (*extra)[k]
		if typed[k] || v == nil {
			continue
		}
		if err := fn(k, func(b []byte) ([]byte, error) { return appendRaw(b, v) }); err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
	}
	return nil
}

func appendRecord(b []byte, r record) ([]byte, error) {
	b = append(b, '{')
	start := len(b)
	err := eachMember(r, func(key string, write func([]byte) ([]byte, error)) (err error) {
		b, err = write(appendKey(b, start, key))
		return err
	})
	return append(b, '}'), err
}

// appendKey appends a key and its colon, after a comma when the object that began at start has a
// member already.
func appendKey(b []byte, start int, key string) []byte {
	if len(b) > start {
		b = append(b, ',')
	}
	return append(appendString(b, key), ':')
}

func appendRaw(b []byte, v json.RawMessage) ([]byte, error) {
	if !json.Valid(v) {
		return nil, fmt.Errorf("not valid JSON: %.40q", v)
	}
	return append(b, v...), nil
}

func recordCodec[T any, P interface {
	*T
	record
}]() codec[T] {
	return codec[T]{
		read: func(v json.RawMessage) (T, bool) {
			var x T
			ms, exact, ok := members(v)
			if !ok || !exact {
				return x, false
			}
			readMembers(P(&x), ms)
			return x, true
		},
		write: func(b []byte, x T) ([]byte, error) { return appendRecord(b, P(&x)) },
	}
}

func orderedCodec[V any](elem codec[V]) codec[Ordered[V]] {
	return codec[Ordered[V]]{
		read: func(v json.RawMessage) (Ordered[V], bool) {
			o := NewOrdered[V]()
			ms, exact, ok := members(v)
			if !ok || !exact {
				return *o, false
			}
			for _, m := range ms {
				x, ok := elem.read(m.value)
				if !ok {
					return *o, false
				}
				o.Set(m.key, x)
			}
			return *o, true
		},
		write: func(b []byte, o Ordered[V]) ([]byte, error) {
			b = append(b, '{')
			start := len(b)
			for _, k := range o.keys {
				var err error
				if b, err = elem.write(appendKey(b, start, k), o.vals[k]); err != nil {
					return nil, fmt.Errorf("%s: %w", k, err)
				}
			}
			return append(b, '}'), nil
		},
	}
}

// ---------- lists and single values ----------

func listCodec[T any](elem codec[T]) codec[[]T] {
	return codec[[]T]{
		read: func(v json.RawMessage) ([]T, bool) {
			var raws []json.RawMessage
			if len(v) == 0 || v[0] != '[' || json.Unmarshal(v, &raws) != nil {
				return nil, false
			}
			out := make([]T, len(raws))
			for i, r := range raws {
				var ok bool
				if out[i], ok = elem.read(r); !ok {
					return nil, false
				}
			}
			return out, true
		},
		write: func(b []byte, list []T) ([]byte, error) {
			b = append(b, '[')
			for i, x := range list {
				if i > 0 {
					b = append(b, ',')
				}
				var err error
				if b, err = elem.write(b, x); err != nil {
					return nil, err
				}
			}
			return append(b, ']'), nil
		},
	}
}

var stringCodec = codec[string]{
	read: func(v json.RawMessage) (s string, ok bool) {
		if len(v) == 0 || v[0] != '"' || !exactString(v) {
			return "", false
		}
		return s, json.Unmarshal(v, &s) == nil
	},
	write: func(b []byte, s string) ([]byte, error) { return appendString(b, s), nil },
}

var boolCodec = codec[bool]{
	read: func(v json.RawMessage) (bool, bool) {
		return string(v) == "true", string(v) == "true" || string(v) == "false"
	},
	write: func(b []byte, v bool) ([]byte, error) { return strconv.AppendBool(b, v), nil },
}

// floatCodec writes NaN and the infinities as null, as JSON.stringify does.
var floatCodec = codec[float64]{
	read:  readFloat,
	write: func(b []byte, v float64) ([]byte, error) { return append(b, jsonx.Num(v)...), nil },
}

var intCodec = codec[int]{
	read: func(v json.RawMessage) (int, bool) {
		f, ok := readFloat(v)
		if !ok || f != math.Trunc(f) || math.Abs(f) >= 1<<53 || int64(int(f)) != int64(f) {
			return 0, false
		}
		return int(f), true
	},
	write: func(b []byte, v int) ([]byte, error) { return strconv.AppendInt(b, int64(v), 10), nil },
}

func readFloat(v json.RawMessage) (float64, bool) {
	if len(v) == 0 || (v[0] != '-' && (v[0] < '0' || v[0] > '9')) {
		return 0, false
	}
	f, err := strconv.ParseFloat(string(v), 64)
	return f, err == nil
}

func appendString(b []byte, s string) []byte {
	// Keys, symbols and ids are plain ASCII and need no encoder.
	if strings.IndexFunc(s, func(r rune) bool { return r < ' ' || r > '~' || r == '"' || r == '\\' }) < 0 {
		return append(append(append(b, '"'), s...), '"')
	}
	q, err := jsonx.Marshal(s)
	if err != nil { // a string always encodes
		panic(err)
	}
	return append(b, q...)
}

// exactString reports whether the JSON string in v is text. JSON can also hold half of a surrogate
// pair ("\ud83d", an emoji cut in two, which JavaScript strings can have), and Go would read that as
// U+FFFD.
func exactString(v []byte) bool {
	if !utf8.Valid(v) {
		return false
	}
	for i := 0; i < len(v); i++ {
		if v[i] != '\\' {
			continue
		}
		u := codeUnit(v[i:])
		switch {
		case u >= 0xd800 && u < 0xdc00:
			if low := codeUnit(v[i+6:]); low < 0xdc00 || low > 0xdfff {
				return false
			}
			i += 11
		case u >= 0xdc00 && u <= 0xdfff:
			return false
		default:
			i++ // the escaped character, which may be a backslash
		}
	}
	return true
}

// codeUnit is the value of the \uXXXX escape that v starts with, or -1.
func codeUnit(v []byte) int {
	if len(v) < 6 || v[0] != '\\' || v[1] != 'u' {
		return -1
	}
	n, err := strconv.ParseUint(string(v[2:6]), 16, 32)
	if err != nil {
		return -1
	}
	return int(n)
}
