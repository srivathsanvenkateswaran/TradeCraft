package backtest

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"tradecraft/internal/jsonx"
)

// Strategies, rules and alerts arrive as JSON that the JS code reads loosely: numbers sent as
// strings, missing fields, JS truthiness, and key order that decides things (quantChecks varies
// the first two whole-number settings in the order the indicators were written). So they are kept
// as decoded JSON values, not structs:
//
//	null -> nil, true/false -> bool, numbers -> float64, strings -> string,
//	arrays -> []any, objects -> *Object (keys in JS order)
//
// map[string]any is accepted wherever an object is read, for Go callers that decoded with
// encoding/json (its keys have no order, so they are read sorted). Undefined marks a key that JS
// holds with the value undefined: JSON.stringify leaves it out.

// Undefined is JS undefined as a value. JSON output skips it in objects and writes null in arrays.
var Undefined = undefined{}

type undefined struct{}

// Object is a JSON object that keeps its keys in JS order: integer-like keys ascending, then the
// rest in the order they were first set.
type Object struct {
	keys []string
	vals map[string]any
}

// NewObject builds an object from key, value pairs.
func NewObject(kv ...any) *Object {
	o := &Object{vals: make(map[string]any, len(kv)/2)}
	for i := 0; i+1 < len(kv); i += 2 {
		o.Set(kv[i].(string), kv[i+1])
	}
	return o
}

// Get returns the value under key. A missing key, or one holding Undefined, reports false.
func (o *Object) Get(key string) (any, bool) {
	if o == nil {
		return nil, false
	}
	v, ok := o.vals[key]
	if !ok || v == Undefined {
		return nil, false
	}
	return v, true
}

// Has reports whether key is an own property (Undefined values included), like Object.hasOwn.
func (o *Object) Has(key string) bool {
	if o == nil {
		return false
	}
	_, ok := o.vals[key]
	return ok
}

// Set sets key, keeping its place when it exists.
func (o *Object) Set(key string, v any) {
	if o.vals == nil {
		o.vals = map[string]any{}
	}
	if _, ok := o.vals[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.vals[key] = v
}

// Delete removes key.
func (o *Object) Delete(key string) {
	if _, ok := o.vals[key]; !ok {
		return
	}
	delete(o.vals, key)
	for i, k := range o.keys {
		if k == key {
			o.keys = append(o.keys[:i:i], o.keys[i+1:]...)
			break
		}
	}
}

// Len is the number of own keys.
func (o *Object) Len() int {
	if o == nil {
		return 0
	}
	return len(o.keys)
}

// Keys lists the keys in JS property order (Object.keys).
func (o *Object) Keys() []string {
	if o == nil {
		return nil
	}
	n := 0
	for _, k := range o.keys {
		if isArrayIndex(k) {
			n++
		}
	}
	if n == 0 {
		return append([]string(nil), o.keys...)
	}
	idx := make([]string, 0, n)
	rest := make([]string, 0, len(o.keys)-n)
	for _, k := range o.keys {
		if isArrayIndex(k) {
			idx = append(idx, k)
		} else {
			rest = append(rest, k)
		}
	}
	sort.Slice(idx, func(i, j int) bool {
		a, _ := strconv.ParseUint(idx[i], 10, 64)
		b, _ := strconv.ParseUint(idx[j], 10, 64)
		return a < b
	})
	return append(idx, rest...)
}

func isArrayIndex(k string) bool {
	if k == "" || len(k) > 10 || (k[0] == '0' && len(k) > 1) {
		return false
	}
	for i := 0; i < len(k); i++ {
		if k[i] < '0' || k[i] > '9' {
			return false
		}
	}
	n, err := strconv.ParseUint(k, 10, 64)
	return err == nil && n < 4294967295
}

// Clone copies the object deeply.
func (o *Object) Clone() *Object {
	if o == nil {
		return nil
	}
	c := &Object{keys: append([]string(nil), o.keys...), vals: make(map[string]any, len(o.vals))}
	for k, v := range o.vals {
		c.vals[k] = Clone(v)
	}
	return c
}

// Clone copies a JSON value deeply; map[string]any becomes *Object.
func Clone(v any) any {
	switch x := v.(type) {
	case *Object:
		return x.Clone()
	case map[string]any:
		return ToObject(x)
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = Clone(e)
		}
		return out
	}
	return v
}

// ToObject converts a map (keys sorted) or an *Object (copied) into an *Object; anything else gives nil.
func ToObject(v any) *Object {
	switch x := v.(type) {
	case *Object:
		return x.Clone()
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		o := &Object{vals: make(map[string]any, len(x))}
		for _, k := range keys {
			o.Set(k, Clone(x[k]))
		}
		return o
	}
	return nil
}

// Plain converts a JSON value into plain Go values (map[string]any for objects), Undefined dropped.
func Plain(v any) any {
	switch x := v.(type) {
	case *Object:
		m := make(map[string]any, len(x.keys))
		for _, k := range x.keys {
			if e := x.vals[k]; e != Undefined {
				m[k] = Plain(e)
			}
		}
		return m
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			if e == Undefined {
				out[i] = nil
			} else {
				out[i] = Plain(e)
			}
		}
		return out
	}
	return v
}

// Prop is operand.key in JS: the value, or Undefined when v has no such own property (or isn't an
// object at all). Prototype properties are not modelled.
func Prop(v any, key string) any {
	switch x := v.(type) {
	case *Object:
		if e, ok := x.vals[key]; ok {
			return e
		}
	case map[string]any:
		if e, ok := x[key]; ok {
			return e
		}
	}
	return Undefined
}

// IsObject reports whether v is a JSON object (not an array).
func IsObject(v any) bool {
	switch v.(type) {
	case *Object, map[string]any:
		return v != (*Object)(nil)
	}
	return false
}

// IsNullish is v == null in JS: null or undefined.
func IsNullish(v any) bool { return v == nil || v == Undefined }

// ---------- JS coercions ----------

// Truthy is JS truthiness.
func Truthy(v any) bool {
	switch x := v.(type) {
	case nil, undefined:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case *Object:
		return x != nil
	}
	if f, ok := number(v); ok {
		return f != 0 && !math.IsNaN(f)
	}
	return true
}

// number reads a Go number (not a string).
func number(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case jsonx.F:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case int32:
		return float64(x), true
	case float32:
		return float64(x), true
	case uint:
		return float64(x), true
	case uint32:
		return float64(x), true
	case uint64:
		return float64(x), true
	case json.Number:
		f, err := strconv.ParseFloat(string(x), 64)
		return f, err == nil
	}
	return 0, false
}

// IsNumber is typeof v === "number".
func IsNumber(v any) bool {
	_, ok := number(v)
	return ok
}

// Num is Number(v): null is 0, undefined NaN, strings parsed the JS way, arrays through their
// string form, objects NaN.
func Num(v any) float64 {
	if f, ok := number(v); ok {
		return f
	}
	switch x := v.(type) {
	case nil:
		return 0
	case undefined:
		return math.NaN()
	case bool:
		if x {
			return 1
		}
		return 0
	case string:
		return StrNum(x)
	case []any:
		return StrNum(String(x))
	}
	return math.NaN()
}

// StrNum is Number(s) for a string: whitespace trimmed, "" is 0, hex/octal/binary prefixes,
// Infinity, and NaN for anything else.
func StrNum(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	switch s {
	case "Infinity", "+Infinity":
		return math.Inf(1)
	case "-Infinity":
		return math.Inf(-1)
	}
	if len(s) > 2 && s[0] == '0' {
		base := 0
		switch s[1] {
		case 'x', 'X':
			base = 16
		case 'o', 'O':
			base = 8
		case 'b', 'B':
			base = 2
		}
		if base != 0 {
			if strings.Contains(s[2:], "_") {
				return math.NaN()
			}
			n, ok := new(big.Int).SetString(s[2:], base)
			if !ok {
				return math.NaN()
			}
			f, _ := new(big.Float).SetInt(n).Float64()
			return f
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c == '.' || c == 'e' || c == 'E' || c == '+' || c == '-') {
			return math.NaN()
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		var ne *strconv.NumError
		if errors.As(err, &ne) && ne.Err == strconv.ErrRange {
			return f
		}
		return math.NaN()
	}
	return f
}

// String is String(v).
func String(v any) string {
	if f, ok := number(v); ok {
		return NumString(f)
	}
	switch x := v.(type) {
	case nil:
		return "null"
	case undefined:
		return "undefined"
	case bool:
		if x {
			return "true"
		}
		return "false"
	case string:
		return x
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			if !IsNullish(e) {
				parts[i] = String(e)
			}
		}
		return strings.Join(parts, ",")
	}
	return "[object Object]"
}

// NumString is String(n) for a number.
func NumString(v float64) string {
	switch {
	case math.IsNaN(v):
		return "NaN"
	case math.IsInf(v, 1):
		return "Infinity"
	case math.IsInf(v, -1):
		return "-Infinity"
	case v == 0:
		return "0"
	}
	abs := math.Abs(v)
	if abs < 1e-6 || abs >= 1e21 {
		s := strconv.FormatFloat(v, 'e', -1, 64)
		// Go writes e-07 and e+21; JavaScript writes e-7 and e+21.
		if i := strings.IndexByte(s, 'e'); i >= 0 && len(s) > i+2 && s[i+2] == '0' {
			s = s[:i+2] + strings.TrimLeft(s[i+2:], "0")
		}
		return s
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// StrictEqual is a === b for JSON values (objects compare by identity).
func StrictEqual(a, b any) bool {
	if x, ok := number(a); ok {
		y, ok := number(b)
		return ok && x == y
	}
	switch x := a.(type) {
	case nil:
		return b == nil
	case undefined:
		return b == Undefined
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case string:
		y, ok := b.(string)
		return ok && x == y
	case *Object:
		y, ok := b.(*Object)
		return ok && x == y
	}
	return false
}

// ToFixed is Number.prototype.toFixed(d): the nearest d-decimal value, ties away from zero (Go's
// formatting rounds ties to even), and String(x) for |x| >= 1e21.
func ToFixed(x float64, d int) string {
	if math.IsNaN(x) {
		return "NaN"
	}
	if math.IsInf(x, 0) || math.Abs(x) >= 1e21 {
		return NumString(x)
	}
	neg := x < 0
	if neg {
		x = -x
	}
	const prec = 512 // exact: 53 bits of x times 10^d (d <= 100)
	v := new(big.Float).SetPrec(prec).SetFloat64(x)
	scale := new(big.Float).SetPrec(prec).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(d)), nil))
	v.Mul(v, scale)
	n, _ := v.Int(nil)
	frac := new(big.Float).SetPrec(prec).Sub(v, new(big.Float).SetPrec(prec).SetInt(n))
	if frac.Cmp(big.NewFloat(0.5)) >= 0 {
		n.Add(n, big.NewInt(1))
	}
	digits := n.String()
	if d > 0 {
		if len(digits) <= d {
			digits = strings.Repeat("0", d-len(digits)+1) + digits
		}
		digits = digits[:len(digits)-d] + "." + digits[len(digits)-d:]
	}
	if neg {
		return "-" + digits
	}
	return digits
}

// Round is Number(v.toFixed(d)) for a finite v; NaN (null in JSON) otherwise. -0 comes back as 0,
// which JSON.stringify writes as "0" either way.
func Round(v float64, d int) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return math.NaN()
	}
	r := StrNum(ToFixed(v, d))
	if r == 0 {
		return 0
	}
	return r
}

// jsRound is Math.round: halves round up.
func jsRound(x float64) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) || x == 0 {
		return x
	}
	if x > 0 && x < 0.5 {
		return 0
	}
	if x < 0 && x >= -0.5 {
		return math.Copysign(0, -1)
	}
	f := math.Floor(x)
	if x-f >= 0.5 {
		f++
	}
	return f
}

// MathRound is Math.round.
func MathRound(x float64) float64 { return jsRound(x) }

// ---------- JSON ----------

// Decode parses JSON the way JSON.parse does, objects as *Object with their key order.
func Decode(b []byte) (any, error) {
	if !json.Valid(b) {
		return nil, errors.New("invalid JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	return decodeValue(dec)
}

func decodeValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			o := &Object{vals: map[string]any{}}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				k, _ := kt.(string)
				v, err := decodeValue(dec)
				if err != nil {
					return nil, err
				}
				o.Set(k, v)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return o, nil
		case '[':
			arr := []any{}
			for dec.More() {
				v, err := decodeValue(dec)
				if err != nil {
					return nil, err
				}
				arr = append(arr, v)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return arr, nil
		}
	case json.Number:
		f, err := strconv.ParseFloat(string(t), 64)
		if err != nil {
			var ne *strconv.NumError
			if !errors.As(err, &ne) || ne.Err != strconv.ErrRange {
				return nil, err
			}
		}
		return f, nil
	case string, bool, nil:
		return t, nil
	}
	return nil, errors.New("unexpected JSON token")
}

// UnmarshalJSON decodes an object keeping its key order.
func (o *Object) UnmarshalJSON(b []byte) error {
	v, err := Decode(b)
	if err != nil {
		return err
	}
	x, ok := v.(*Object)
	if !ok {
		return errors.New("not a JSON object")
	}
	*o = *x
	return nil
}

// MarshalJSON writes the object as JSON.stringify does.
func (o *Object) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	if err := writeJSON(&buf, o); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Marshal is JSON.stringify(v).
func Marshal(v any) ([]byte, error) {
	var buf bytes.Buffer
	if err := writeJSON(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// MarshalIndent is JSON.stringify(v, null, 2), the format the Node app saves its files in.
func MarshalIndent(v any) ([]byte, error) {
	b, err := Marshal(v)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := json.Indent(&out, b, "", "  "); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func writeJSON(buf *bytes.Buffer, v any) error {
	if f, ok := number(v); ok {
		buf.WriteString(numJSON(f))
		return nil
	}
	switch x := v.(type) {
	case nil, undefined:
		buf.WriteString("null")
	case bool:
		buf.WriteString(strconv.FormatBool(x))
	case string:
		quote(buf, x)
	case []any:
		buf.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := writeJSON(buf, e); err != nil {
				return err
			}
		}
		buf.WriteByte(']')
	case *Object:
		if x == nil {
			buf.WriteString("null")
			return nil
		}
		buf.WriteByte('{')
		first := true
		for _, k := range x.Keys() {
			e := x.vals[k]
			if e == Undefined {
				continue
			}
			if !first {
				buf.WriteByte(',')
			}
			first = false
			quote(buf, k)
			buf.WriteByte(':')
			if err := writeJSON(buf, e); err != nil {
				return err
			}
		}
		buf.WriteByte('}')
	case map[string]any:
		return writeJSON(buf, ToObject(x))
	default:
		b, err := jsonx.Marshal(v)
		if err != nil {
			return err
		}
		buf.Write(b)
	}
	return nil
}

// numJSON is a number as JSON.stringify writes it (null for NaN and ±Infinity, 0 for -0).
func numJSON(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "null"
	}
	return NumString(v)
}

const hexDigits = "0123456789abcdef"

// quote writes s as a JSON string the way JSON.stringify does: no HTML escaping.
func quote(buf *bytes.Buffer, s string) {
	buf.WriteByte('"')
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			switch c {
			case '"':
				buf.WriteString(`\"`)
			case '\\':
				buf.WriteString(`\\`)
			case '\b':
				buf.WriteString(`\b`)
			case '\f':
				buf.WriteString(`\f`)
			case '\n':
				buf.WriteString(`\n`)
			case '\r':
				buf.WriteString(`\r`)
			case '\t':
				buf.WriteString(`\t`)
			default:
				if c < 0x20 {
					buf.WriteString(`\u00`)
					buf.WriteByte(hexDigits[c>>4])
					buf.WriteByte(hexDigits[c&0xf])
				} else {
					buf.WriteByte(c)
				}
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			buf.WriteString(`�`)
		} else {
			buf.WriteString(s[i : i+size])
		}
		i += size
	}
	buf.WriteByte('"')
}
