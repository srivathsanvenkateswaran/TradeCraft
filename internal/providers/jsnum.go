package providers

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
	"unsafe"
)

// JavaScript number semantics. The Node app coerces upstream strings with Number(x) (written +x)
// and parseFloat; these reproduce both, so a price string becomes the same number in Go.

var nan = math.NaN()

// jsNumber is Number(s) for a string: whitespace trimmed, "" is 0, hex/octal/binary
// prefixes, Infinity, and NaN for anything else.
func jsNumber(s string) float64 {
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
			v, err := strconv.ParseUint(s[2:], base, 64)
			if err != nil || strings.Contains(s[2:], "_") {
				return nan
			}
			return float64(v)
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c == '.' || c == 'e' || c == 'E' || c == '+' || c == '-') {
			return nan
		}
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		var ne *strconv.NumError
		if errors.As(err, &ne) && ne.Err == strconv.ErrRange {
			return v
		}
		return nan
	}
	return v
}

var floatPrefix = regexp.MustCompile(`^[+-]?(Infinity|\d+\.?\d*(?:[eE][+-]?\d+)?|\.\d+(?:[eE][+-]?\d+)?)`)

// jsParseFloat is parseFloat(s): the longest numeric prefix, NaN when there is none.
func jsParseFloat(s string) float64 {
	s = strings.TrimLeft(s, " \t\n\r\v\f")
	m := floatPrefix.FindString(s)
	if m == "" {
		return nan
	}
	if strings.HasSuffix(m, "Infinity") {
		if m[0] == '-' {
			return math.Inf(-1)
		}
		return math.Inf(1)
	}
	v, _ := strconv.ParseFloat(m, 64)
	return v
}

var numStrip = strings.NewReplacer("$", "", ",", "", "%", "", " ", "", "\t", "", "\n", "", "\r", "", "\v", "", "\f", "")

// nqNum is the Node app's num(): Nasdaq's "$1,234.50" and "-1.2%" as numbers, 0 when unreadable.
func nqNum(raw json.RawMessage) float64 {
	if len(raw) == 0 || string(raw) == "null" {
		return 0
	}
	s := string(raw)
	if raw[0] == '"' {
		if u, err := strconv.Unquote(s); err == nil {
			s = u
		}
	}
	v := jsParseFloat(numStrip.Replace(s))
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

// jsValueNumber is Number(v) for one JSON value: strings coerced, null and false 0, true 1.
func jsValueNumber(b []byte) float64 {
	b = bytes.TrimSpace(b)
	if len(b) == 0 {
		return nan
	}
	switch b[0] {
	case '"':
		if bytes.IndexByte(b, '\\') < 0 && len(b) >= 2 {
			return jsNumber(unsafe.String(unsafe.SliceData(b[1:len(b)-1]), len(b)-2))
		}
		s, err := strconv.Unquote(string(b))
		if err != nil {
			return nan
		}
		return jsNumber(s)
	case 'n', 'f':
		return 0
	case 't':
		return 1
	case '{', '[':
		return nan
	}
	v, err := strconv.ParseFloat(unsafe.String(unsafe.SliceData(b), len(b)), 64)
	if err != nil {
		return nan
	}
	return v
}

// jnum decodes a JSON number or numeric string the way +x does.
type jnum float64

func (n *jnum) UnmarshalJSON(b []byte) error {
	*n = jnum(jsValueNumber(b))
	return nil
}

// at returns v[i] as a float, NaN (JS undefined) when out of range.
func at(v []jnum, i int) float64 {
	if i < len(v) {
		return float64(v[i])
	}
	return nan
}

// jsNumString is String(n) for a number.
func jsNumString(v float64) string {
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

// commas is n.toLocaleString() in en-US for an integer: 12345 -> "12,345".
func commas(n int) string {
	s := strconv.Itoa(n)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// jsSlice is String(s).slice(0, n): the first n UTF-16 code units.
func jsSlice(s string, n int) string {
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

// jsLen is s.length (UTF-16 code units).
func jsLen(s string) int { return len(utf16.Encode([]rune(s))) }

// encodeURIComponent escapes everything but A-Z a-z 0-9 - _ . ! ~ * ' ( ).
func encodeURIComponent(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' ||
			strings.IndexByte("-_.!~*'()", c) >= 0 {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hex[c>>4])
		b.WriteByte(hex[c&15])
	}
	return b.String()
}

// ---------- row scanner ----------

var errNotRows = errors.New("not an array of rows")

// scanRows walks a JSON array of arrays (klines, OHLC rows) without building a value per cell.
// fn gets the first len(vals) cells of each row as numbers (+x semantics; NaN when missing).
// A reply that isn't an array yields no rows, as rows.length is falsy in the Node app.
func scanRows(b []byte, cols int, fn func(vals []float64)) error {
	s := rowScanner{b: b}
	s.ws()
	if !s.eat('[') {
		if s.i < len(s.b) {
			if err := s.skip(); err != nil {
				return err
			}
			return nil
		}
		return errNotRows
	}
	vals := make([]float64, cols)
	s.ws()
	if s.eat(']') {
		return nil
	}
	for {
		s.ws()
		for k := range vals {
			vals[k] = nan
		}
		if s.eat('[') {
			s.ws()
			if !s.eat(']') {
				for k := 0; ; k++ {
					s.ws()
					start := s.i
					if err := s.skip(); err != nil {
						return err
					}
					if k < cols {
						vals[k] = jsValueNumber(s.b[start:s.i])
					}
					s.ws()
					if s.eat(',') {
						continue
					}
					if s.eat(']') {
						break
					}
					return errNotRows
				}
			}
		} else if err := s.skip(); err != nil {
			return err
		}
		fn(vals)
		s.ws()
		if s.eat(',') {
			continue
		}
		if s.eat(']') {
			return nil
		}
		return errNotRows
	}
}

type rowScanner struct {
	b []byte
	i int
}

func (s *rowScanner) ws() {
	for s.i < len(s.b) {
		switch s.b[s.i] {
		case ' ', '\t', '\n', '\r':
			s.i++
		default:
			return
		}
	}
}

func (s *rowScanner) eat(c byte) bool {
	if s.i < len(s.b) && s.b[s.i] == c {
		s.i++
		return true
	}
	return false
}

// skip moves past one JSON value.
func (s *rowScanner) skip() error {
	if s.i >= len(s.b) {
		return errNotRows
	}
	switch s.b[s.i] {
	case '"':
		s.i++
		for s.i < len(s.b) {
			switch s.b[s.i] {
			case '\\':
				s.i += 2
				continue
			case '"':
				s.i++
				return nil
			}
			s.i++
		}
		return errNotRows
	case '[', '{':
		depth := 0
		for s.i < len(s.b) {
			switch s.b[s.i] {
			case '"':
				if err := s.skip(); err != nil {
					return err
				}
				continue
			case '[', '{':
				depth++
			case ']', '}':
				depth--
				if depth == 0 {
					s.i++
					return nil
				}
			}
			s.i++
		}
		return errNotRows
	}
	start := s.i
	for s.i < len(s.b) {
		switch s.b[s.i] {
		case ',', ']', '}', ' ', '\t', '\n', '\r':
			if s.i == start {
				return errNotRows
			}
			return nil
		}
		s.i++
	}
	if s.i == start {
		return errNotRows
	}
	return nil
}

// ---------- ordered objects ----------

type kv struct {
	Key string
	Val json.RawMessage
}

// orderedObject lists a JSON object's members in document order (Object.entries keeps it;
// a Go map wouldn't). Anything that isn't an object gives no members.
func orderedObject(raw []byte) []kv {
	dec := json.NewDecoder(bytes.NewReader(raw))
	t, err := dec.Token()
	if err != nil || t != json.Delim('{') {
		return nil
	}
	var out []kv
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return out
		}
		k, _ := t.(string)
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return out
		}
		out = append(out, kv{k, v})
	}
	return out
}

// truthy is JavaScript truthiness for a raw JSON value (absent counts as undefined).
func truthy(raw json.RawMessage) bool {
	s := string(bytes.TrimSpace(raw))
	switch s {
	case "", "null", "false", "0", `""`, "-0":
		return false
	}
	if v, err := strconv.ParseFloat(s, 64); err == nil && v == 0 {
		return false
	}
	return true
}
