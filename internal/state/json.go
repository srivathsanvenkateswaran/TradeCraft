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
	"unicode/utf16"
	"unicode/utf8"

	"tradecraft/internal/jsonx"
)

// A writer collects JSON. err is the first thing that couldn't be written.
type writer struct {
	b   []byte
	err error
	// replaced is set when a typed value was written in the place of one that didn't fit its type and
	// that isn't null. The file has that value and the new one won't.
	replaced bool
}

func (w *writer) raw(v json.RawMessage) {
	if !json.Valid(v) {
		w.fail(fmt.Errorf("not valid JSON: %.40q", v))
		return
	}
	w.b = append(w.b, v...)
}

func (w *writer) fail(err error) {
	if w.err == nil {
		w.err = err
	}
}

// key writes a key and its colon, after a comma when the object that began at start has a member
// already.
func (w *writer) key(start int, key string) {
	if len(w.b) > start {
		w.b = append(w.b, ',')
	}
	w.b = append(appendString(w.b, key), ':')
}

// A codec reads and writes one kind of JSON value. read gets valid JSON and reports false when the
// value is of another kind or can't be held without changing it; the caller then keeps the raw JSON.
type codec[T any] struct {
	read  func(v json.RawMessage) (T, bool)
	write func(w *writer, v T)
}

// A field ties a key of an object to a field of its struct.
type field struct {
	key string
	// read fills the struct's field. When it reports false the field is nil.
	read func(v json.RawMessage) bool
	// write is nil when the struct's field is.
	write func(w *writer)
	// at points to the struct's field. take sets the field to what another struct's at points to.
	at   any
	take func(at any)
}

// A record is a struct for a JSON object. fields is its typed keys, in the order they are written, and
// its Extra.
type record interface {
	fields() ([]field, *map[string]json.RawMessage)
}

func optional[T any](key string, p **T, c codec[T]) field {
	f := field{key: key, at: p, take: func(at any) { *p = *at.(**T) }, read: func(v json.RawMessage) bool {
		*p = nil
		x, ok := c.read(v)
		if ok {
			*p = &x
		}
		return ok
	}}
	if *p != nil {
		f.write = func(w *writer) { c.write(w, **p) }
	}
	return f
}

func array[T any](key string, p *[]T, elem codec[T]) field {
	c := listCodec(elem)
	f := field{key: key, at: p, take: func(at any) { *p = *at.(*[]T) }, read: func(v json.RawMessage) bool {
		var ok bool
		*p, ok = c.read(v)
		return ok
	}}
	if *p != nil {
		f.write = func(w *writer) { c.write(w, *p) }
	}
	return f
}

// raw is a key whose value is kept as it is, null included.
func raw(key string, p *json.RawMessage) field {
	f := field{key: key, at: p, take: func(at any) { *p = *at.(*json.RawMessage) }, read: func(v json.RawMessage) bool {
		*p = v
		return v != nil
	}}
	if *p != nil {
		f.write = func(w *writer) { w.raw(*p) }
	}
	return f
}

// ---------- objects ----------

type member struct {
	key   string
	value json.RawMessage
}

// members is what a JSON object holds, in order. Of two members with the same key it has the last
// value in the first one's place, as JSON.parse does. ok is false when v isn't an object.
func members(v json.RawMessage) (ms []member, ok bool) {
	dec := json.NewDecoder(bytes.NewReader(v))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, false
	}
	at := map[string]int{}
	for dec.More() {
		from := dec.InputOffset()
		if _, err := dec.Token(); err != nil {
			return nil, false
		}
		// The key from its own text: the decoder's string has U+FFFD for whatever isn't Unicode, and two
		// such keys would be one.
		text := v[from:dec.InputOffset()]
		key := unquote(text[bytes.IndexByte(text, '"'):])
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return nil, false
		}
		if i, twice := at[key]; twice {
			ms[i].value = val
			continue
		}
		at[key] = len(ms)
		ms = append(ms, member{key, val})
	}
	return ms, true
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

// takeMember gives key the value it has in from, which the two records share afterwards.
func takeMember(to, from record, key string) {
	fields, extra := to.fields()
	others, otherExtra := from.fields()
	setMember(fields, extra, key, (*otherExtra)[key])
	if i := slices.IndexFunc(fields, func(f field) bool { return f.key == key }); i >= 0 && (*otherExtra)[key] == nil {
		fields[i].take(others[i].at)
	}
}

// eachMember calls fn for every key that r has: the typed ones in the struct's order, then those of
// Extra, sorted. replaces says that a typed key has a value in Extra too, which isn't null and which
// the typed one replaces.
func eachMember(r record, fn func(key string, replaces bool, write func(*writer))) {
	fields, extra := r.fields()
	typed := map[string]bool{}
	for _, f := range fields {
		if f.write == nil {
			continue
		}
		old, both := (*extra)[f.key]
		if both {
			typed[f.key] = true
		}
		fn(f.key, isOdd(old), f.write)
	}
	for _, k := range slices.Sorted(maps.Keys(*extra)) {
		if v := (*extra)[k]; v != nil && !typed[k] {
			fn(k, false, func(w *writer) { w.raw(v) })
		}
	}
}

// isOdd reports whether v, which is kept raw because it didn't fit, holds anything to lose.
func isOdd(v json.RawMessage) bool { return v != nil && string(v) != "null" }

func (w *writer) record(r record) {
	w.b = append(w.b, '{')
	start := len(w.b)
	eachMember(r, func(key string, replaces bool, write func(*writer)) {
		w.key(start, key)
		write(w)
		w.replaced = w.replaced || replaces
	})
	w.b = append(w.b, '}')
}

func recordCodec[T any, P interface {
	*T
	record
}]() codec[T] {
	return codec[T]{
		read: func(v json.RawMessage) (T, bool) {
			var x T
			ms, ok := members(v)
			readMembers(P(&x), ms)
			return x, ok
		},
		write: func(w *writer, x T) { w.record(P(&x)) },
	}
}

// orderedCodec keeps a member whose value elem can't read as it is, so that one odd value doesn't hide
// the others.
func orderedCodec[V any](elem codec[V]) codec[Ordered[V]] {
	return codec[Ordered[V]]{
		read: func(v json.RawMessage) (Ordered[V], bool) {
			o := NewOrdered[V]()
			ms, ok := members(v)
			for _, m := range ms {
				if x, ok := elem.read(m.value); ok {
					o.Set(m.key, x)
				} else {
					o.setOdd(m.key, m.value)
				}
			}
			return *o, ok
		},
		write: func(w *writer, o Ordered[V]) {
			w.b = append(w.b, '{')
			start := len(w.b)
			for _, k := range o.keys {
				w.key(start, k)
				if v, ok := o.vals[k]; ok {
					elem.write(w, v)
					w.replaced = w.replaced || isOdd(o.odd[k])
				} else {
					w.raw(o.odd[k])
				}
			}
			w.b = append(w.b, '}')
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
		write: func(w *writer, list []T) {
			w.b = append(w.b, '[')
			for i, x := range list {
				if i > 0 {
					w.b = append(w.b, ',')
				}
				elem.write(w, x)
			}
			w.b = append(w.b, ']')
		},
	}
}

var stringCodec = codec[string]{
	read: func(v json.RawMessage) (string, bool) {
		if len(v) == 0 || v[0] != '"' {
			return "", false
		}
		return unquote(v), true
	},
	write: func(w *writer, s string) { w.b = appendString(w.b, s) },
}

var boolCodec = codec[bool]{
	read: func(v json.RawMessage) (bool, bool) {
		return string(v) == "true", string(v) == "true" || string(v) == "false"
	},
	write: func(w *writer, v bool) { w.b = strconv.AppendBool(w.b, v) },
}

// floatCodec writes NaN and the infinities as null, as JSON.stringify does.
var floatCodec = codec[float64]{
	read:  readFloat,
	write: func(w *writer, v float64) { w.b = append(w.b, jsonx.Num(v)...) },
}

var intCodec = codec[int]{
	read: func(v json.RawMessage) (int, bool) {
		f, ok := readFloat(v)
		if !ok || f != math.Trunc(f) || math.Abs(f) >= 1<<53 || int64(int(f)) != int64(f) {
			return 0, false
		}
		return int(f), true
	},
	write: func(w *writer, v int) { w.b = strconv.AppendInt(w.b, int64(v), 10) },
}

func readFloat(v json.RawMessage) (float64, bool) {
	if len(v) == 0 || (v[0] != '-' && (v[0] < '0' || v[0] > '9')) {
		return 0, false
	}
	f, err := strconv.ParseFloat(string(v), 64)
	return f, err == nil
}

// ---------- strings ----------

// JSON can hold strings that aren't Unicode: half of a surrogate pair ("\ud83d", an emoji cut in two,
// which JavaScript strings can have) and, in a damaged file, bytes that aren't UTF-8. encoding/json reads
// both as U+FFFD. unquote and appendString keep them, each half as the three bytes that UTF-8 would have
// for its number (an encoding known as WTF-8), so that every string comes back as it was. Go code sees
// invalid UTF-8 in such a string and draws U+FFFD.

// unquote is the text of a JSON string, which must be valid.
func unquote(v []byte) string {
	v = v[1 : len(v)-1]
	if bytes.IndexByte(v, '\\') < 0 {
		return string(v)
	}
	out := make([]byte, 0, len(v))
	for i := 0; i < len(v); i++ {
		if v[i] != '\\' {
			out = append(out, v[i])
			continue
		}
		i++
		switch v[i] {
		case 'b':
			out = append(out, '\b')
		case 'f':
			out = append(out, '\f')
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 't':
			out = append(out, '\t')
		case 'u':
			u := hex4(v[i+1:])
			i += 4
			if utf16.IsSurrogate(u) && bytes.HasPrefix(v[i+1:], []byte(`\u`)) {
				if r := utf16.DecodeRune(u, hex4(v[i+3:])); r != utf8.RuneError {
					out = utf8.AppendRune(out, r)
					i += 6
					continue
				}
			}
			if utf16.IsSurrogate(u) {
				out = append(out, 0xe0|byte(u>>12), 0x80|byte(u>>6)&0x3f, 0x80|byte(u)&0x3f)
			} else {
				out = utf8.AppendRune(out, u)
			}
		default: // a quote, a slash or a backslash
			out = append(out, v[i])
		}
	}
	return string(out)
}

func hex4(v []byte) rune {
	n, _ := strconv.ParseUint(string(v[:4]), 16, 32)
	return rune(n)
}

// appendString appends s as a JSON string.
func appendString(b []byte, s string) []byte {
	b = append(b, '"')
	for len(s) > 0 {
		n := strings.IndexFunc(s, func(r rune) bool { return r < ' ' || r == '"' || r == '\\' || r == utf8.RuneError })
		if n < 0 {
			n = len(s)
		}
		b, s = append(b, s[:n]...), s[n:]
		if s == "" {
			break
		}
		r, size := utf8.DecodeRuneInString(s)
		switch {
		case size > 1: // U+FFFD itself
			b = append(b, s[:size]...)
		case r != utf8.RuneError:
			q, err := jsonx.Marshal(s[:size])
			if err != nil { // a string always encodes
				panic(err)
			}
			b = append(b, q[1:len(q)-1]...)
		case half(s) != 0 && !(half(s) < 0xdc00 && half(s[3:]) >= 0xdc00):
			b = fmt.Appendf(b, `\u%04x`, half(s))
			size = 3
		default:
			// Also two halves that make a pair. Escaped they would be read as one character, and unquote
			// makes them only from bytes that were in the file as they are.
			if half(s) != 0 {
				size = 6
			}
			b = append(b, s[:size]...)
		}
		s = s[size:]
	}
	return append(b, '"')
}

// half is the half of a surrogate pair that s starts with, or 0.
func half(s string) rune {
	if len(s) < 3 || s[0] != 0xed || s[1]&0xe0 != 0xa0 || s[2]&0xc0 != 0x80 {
		return 0
	}
	return 0xd000 | rune(s[1]&0x3f)<<6 | rune(s[2]&0x3f)
}
