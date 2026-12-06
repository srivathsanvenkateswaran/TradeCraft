package marketinfo

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"math/big"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"tradecraft/internal/jsonx"
)

// The Node app reads Nasdaq's and CoinGecko's replies with JavaScript's loose rules (truthiness,
// String(x), parseFloat, property order) and passes many fields through as they came. To give
// the same JSON, upstream replies are decoded into JS-like values:
//
//	nil        undefined (a missing property; omitted from objects, as JSON.stringify does)
//	Null       null
//	bool, string
//	Num        a number
//	[]any      an array
//	*Object    an object, keeping JavaScript's property order

// Num is a JavaScript number in JSON: NaN and ±Infinity are written as null and -0 as 0, as
// JSON.stringify does.
type Num float64

// MarshalJSON implements json.Marshaler.
func (n Num) MarshalJSON() ([]byte, error) {
	if n == 0 {
		return []byte("0"), nil
	}
	return jsonx.Num(float64(n)), nil
}

func numPtr(f float64) *Num {
	n := Num(f)
	return &n
}

type nullT struct{}

func (nullT) MarshalJSON() ([]byte, error) { return []byte("null"), nil }

// Null is JSON null (as opposed to nil, a missing value).
var Null any = nullT{}

// Object is a decoded JSON object. Keys enumerate in JavaScript's order: array-index keys
// ascending, then the rest in the order they first appeared.
type Object struct {
	keys []string
	vals map[string]any
}

func newObject() *Object { return &Object{vals: map[string]any{}} }

func (o *Object) set(k string, v any) {
	if _, ok := o.vals[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.vals[k] = v
}

// Get returns the value under k, nil when absent.
func (o *Object) Get(k string) any { return o.vals[k] }

// Keys is Object.keys(o).
func (o *Object) Keys() []string {
	var idx, rest []string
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

// MarshalJSON writes the object in JavaScript's key order, leaving out undefined values.
func (o *Object) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	first := true
	for _, k := range o.Keys() {
		v := o.vals[k]
		if v == nil {
			continue
		}
		vb, err := jsonx.Marshal(v)
		if err != nil {
			return nil, err
		}
		kb, _ := jsonx.Marshal(k)
		if !first {
			b.WriteByte(',')
		}
		first = false
		b.Write(kb)
		b.WriteByte(':')
		b.Write(vb)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func isArrayIndex(k string) bool {
	if k == "" || len(k) > 10 || (k[0] == '0' && k != "0") {
		return false
	}
	for i := 0; i < len(k); i++ {
		if k[i] < '0' || k[i] > '9' {
			return false
		}
	}
	n, _ := strconv.ParseUint(k, 10, 64)
	return n < 1<<32-1
}

// parseJSON is JSON.parse for a reply body.
func parseJSON(b []byte) (any, error) {
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")) // res.json() drops a BOM
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	v, err := decodeValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("Unexpected non-whitespace character after JSON")
	}
	return v, nil
}

func decodeValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case nil:
		return Null, nil
	case bool, string:
		return t, nil
	case json.Number:
		f, err := strconv.ParseFloat(string(t), 64)
		if err != nil && !errors.Is(err, strconv.ErrRange) {
			return nil, err
		}
		return Num(f), nil
	case json.Delim:
		switch t {
		case '[':
			arr := []any{}
			for dec.More() {
				v, err := decodeValue(dec)
				if err != nil {
					return nil, err
				}
				arr = append(arr, v)
			}
			_, err := dec.Token()
			return arr, err
		case '{':
			o := newObject()
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				v, err := decodeValue(dec)
				if err != nil {
					return nil, err
				}
				o.set(kt.(string), v)
			}
			_, err := dec.Token()
			return o, err
		}
	}
	return nil, errors.New("unexpected JSON token")
}

// ---------- property access ----------

// typeError is the TypeError JavaScript throws reading a property of null or undefined.
func typeError(base any, key string) error {
	what := "undefined"
	if base == Null {
		what = "null"
	}
	return errors.New("Cannot read properties of " + what + " (reading '" + key + "')")
}

// prop is v[key]: an error when v is null or undefined.
func prop(v any, key string) (any, error) {
	switch x := v.(type) {
	case nil, nullT:
		return nil, typeError(v, key)
	case *Object:
		return x.vals[key], nil
	case []any:
		if key == "length" {
			return Num(len(x)), nil
		}
		if isArrayIndex(key) {
			if i, _ := strconv.Atoi(key); i < len(x) {
				return x[i], nil
			}
		}
	case string:
		u := utf16.Encode([]rune(x))
		if key == "length" {
			return Num(len(u)), nil
		}
		if isArrayIndex(key) {
			if i, _ := strconv.Atoi(key); i < len(u) {
				return string(utf16.Decode(u[i : i+1])), nil
			}
		}
	}
	return nil, nil
}

// opt is v?.key: undefined when v is null or undefined.
func opt(v any, keys ...string) any {
	for _, k := range keys {
		if v == nil || v == Null {
			return nil
		}
		v, _ = prop(v, k)
	}
	return v
}

// values is Object.values(v).
func values(v any) []any {
	switch x := v.(type) {
	case *Object:
		var out []any
		for _, k := range x.Keys() {
			out = append(out, x.vals[k])
		}
		return out
	case []any:
		return x
	case string:
		var out []any
		for _, u := range utf16.Encode([]rune(x)) {
			out = append(out, string(utf16.Decode([]uint16{u})))
		}
		return out
	}
	return nil
}

// keys is Object.keys(v).
func keys(v any) []string {
	switch x := v.(type) {
	case *Object:
		return x.Keys()
	case []any:
		out := make([]string, len(x))
		for i := range x {
			out[i] = strconv.Itoa(i)
		}
		return out
	case string:
		n := len(utf16.Encode([]rune(x)))
		out := make([]string, n)
		for i := range out {
			out[i] = strconv.Itoa(i)
		}
		return out
	}
	return nil
}

// ---------- coercions ----------

// truthy is Boolean(v).
func truthy(v any) bool {
	switch x := v.(type) {
	case nil, nullT:
		return false
	case bool:
		return x
	case Num:
		return x != 0 && !math.IsNaN(float64(x))
	case string:
		return x != ""
	}
	return true
}

// or is a || b.
func or(a, b any) any {
	if truthy(a) {
		return a
	}
	return b
}

// toString is String(v).
func toString(v any) string {
	switch x := v.(type) {
	case nil:
		return "undefined"
	case nullT:
		return "null"
	case bool:
		return strconv.FormatBool(x)
	case Num:
		return numString(float64(x))
	case string:
		return x
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			if e != nil && e != Null {
				parts[i] = toString(e)
			}
		}
		return strings.Join(parts, ",")
	}
	return "[object Object]"
}

// toNumber is Number(v).
func toNumber(v any) float64 {
	switch x := v.(type) {
	case nil:
		return math.NaN()
	case nullT:
		return 0
	case bool:
		if x {
			return 1
		}
		return 0
	case Num:
		return float64(x)
	case string:
		return Number(x)
	case []any:
		return Number(toString(x))
	}
	return math.NaN()
}

// numString is Number#toString.
func numString(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case f == 0:
		return "0"
	}
	return string(jsonx.Num(f))
}

// jsSpace is a WhiteSpace or LineTerminator character: what trim() removes and \s matches.
func jsSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xA0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000, 0xFEFF:
		return true
	}
	return r >= 0x2000 && r <= 0x200A
}

// trim is String#trim.
func trim(s string) string { return strings.TrimFunc(s, jsSpace) }

// collapseSpace is s.replace(/\s+/g, " ").
func collapseSpace(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		if jsSpace(r) {
			if !in {
				b.WriteByte(' ')
			}
			in = true
			continue
		}
		in = false
		b.WriteRune(r)
	}
	return b.String()
}

var (
	decimalRe     = regexp.MustCompile(`^[+-]?(?:Infinity|\d+\.?\d*(?:[eE][+-]?\d+)?|\.\d+(?:[eE][+-]?\d+)?)$`)
	radixRe       = regexp.MustCompile(`^0(?:[xX][0-9a-fA-F]+|[oO][0-7]+|[bB][01]+)$`)
	floatPrefixRe = regexp.MustCompile(`^[+-]?(?:Infinity|\d+(?:\.\d*)?(?:[eE][+-]?\d+)?|\.\d+(?:[eE][+-]?\d+)?)`)
)

// Number is JavaScript's Number(s) for a string: whitespace trimmed, "" is 0, 0x/0o/0b
// prefixes, Infinity, and NaN for anything else.
func Number(s string) float64 {
	s = trim(s)
	switch {
	case s == "":
		return 0
	case decimalRe.MatchString(s):
		return parseDecimal(s)
	case radixRe.MatchString(s):
		base := map[byte]int{'x': 16, 'o': 8, 'b': 2}[s[1]|0x20]
		n, _ := new(big.Int).SetString(s[2:], base)
		f, _ := new(big.Float).SetInt(n).Float64()
		return f
	}
	return math.NaN()
}

func parseDecimal(s string) float64 {
	if strings.HasSuffix(s, "Infinity") {
		if s[0] == '-' {
			return math.Inf(-1)
		}
		return math.Inf(1)
	}
	f, _ := strconv.ParseFloat(s, 64) // out of range: ±Inf or 0, as in JavaScript
	return f
}

// parseFloat is JavaScript's parseFloat(s): the longest numeric prefix, NaN when there is none.
func parseFloat(s string) float64 {
	m := floatPrefixRe.FindString(strings.TrimLeftFunc(s, jsSpace))
	if m == "" {
		return math.NaN()
	}
	return parseDecimal(m)
}

// sliceUTF16 is s.slice(0, n): the first n UTF-16 code units. A surrogate pair cut in half
// is dropped (JavaScript would keep the lone high surrogate).
func sliceUTF16(s string, n int) string {
	units := 0
	for i, r := range s {
		w := 1
		if r > 0xFFFF {
			w = 2
		}
		if units+w > n {
			return s[:i]
		}
		units += w
	}
	return s
}

// validUTF8 decodes bytes as res.text() does: a leading BOM dropped, bad bytes as U+FFFD.
func validUTF8(b []byte) string {
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	if utf8.Valid(b) {
		return string(b)
	}
	var sb strings.Builder
	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		sb.WriteRune(r) // RuneError for each bad byte
		b = b[size:]
	}
	return sb.String()
}

// ---------- number formatting ----------

// jsRound is Math.round.
func jsRound(x float64) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return x
	}
	r := math.Floor(x)
	if x-r >= 0.5 {
		r++
	}
	if r == 0 && (x < 0 || math.Signbit(x)) {
		return math.Copysign(0, -1)
	}
	return r
}

// toFixed is Number#toFixed(digits): the exact value rounded half up.
func toFixed(x float64, digits int) string {
	if math.IsNaN(x) {
		return "NaN"
	}
	if math.Abs(x) >= 1e21 || math.IsInf(x, 0) {
		return numString(x)
	}
	neg := x < 0
	if neg {
		x = -x
	}
	const prec = 2400
	v := new(big.Float).SetPrec(prec).SetFloat64(x)
	scale := new(big.Float).SetPrec(prec).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil))
	v.Mul(v, scale)
	v.Add(v, new(big.Float).SetPrec(prec).SetFloat64(0.5))
	n, _ := v.Int(nil)
	s := n.String()
	if digits > 0 {
		if len(s) <= digits {
			s = strings.Repeat("0", digits-len(s)+1) + s
		}
		s = s[:len(s)-digits] + "." + s[len(s)-digits:]
	}
	if neg {
		s = "-" + s
	}
	return s
}

// group puts en-US thousands separators into a string of digits.
func group(digits string) string {
	var b strings.Builder
	for i := 0; i < len(digits); i++ {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteByte(digits[i])
	}
	return b.String()
}

// shortestDigits is the shortest round-trip decimal of a positive finite x: its digits and
// the power of ten of the first one (x = 0.d1d2d3... * 10^(exp+1)).
func shortestDigits(x float64) (string, int) {
	s := strconv.FormatFloat(x, 'e', -1, 64)
	mant, e, _ := strings.Cut(s, "e")
	exp, _ := strconv.Atoi(e)
	return strings.Replace(mant, ".", "", 1), exp
}

// locale is x.toLocaleString("en-US") with at most maxSig significant digits (0: the default
// of at most three fraction digits; only used here for integers).
func locale(x float64, maxSig int) string {
	switch {
	case math.IsNaN(x):
		return "NaN"
	case math.IsInf(x, 1):
		return "∞"
	case math.IsInf(x, -1):
		return "-∞"
	}
	sign := ""
	if math.Signbit(x) {
		sign = "-"
		x = -x
	}
	if x == 0 {
		return sign + "0"
	}
	digits, exp := shortestDigits(x)
	if maxSig == 0 {
		maxSig = exp + 1 + 3
	}
	if maxSig <= 0 {
		return sign + "0"
	}
	if len(digits) > maxSig {
		up := digits[maxSig] >= '5' // ICU rounds the shortest decimal half away from zero
		digits = digits[:maxSig]
		if up {
			b := []byte(digits)
			i := len(b) - 1
			for ; i >= 0 && b[i] == '9'; i-- {
				b[i] = '0'
			}
			if i < 0 {
				b = append([]byte{'1'}, b...)
				exp++
			} else {
				b[i]++
			}
			digits = string(b)
		}
	}
	digits = strings.TrimRight(digits, "0")
	if digits == "" {
		return sign + "0"
	}
	var intPart, frac string
	switch {
	case exp < 0:
		intPart, frac = "0", strings.Repeat("0", -exp-1)+digits
	case len(digits) <= exp+1:
		intPart = digits + strings.Repeat("0", exp+1-len(digits))
	default:
		intPart, frac = digits[:exp+1], digits[exp+1:]
	}
	out := sign + group(intPart)
	if frac != "" {
		out += "." + frac
	}
	return out
}
