package imports

import (
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The CSV parser has to read a file exactly as the Node app does, so these mirror the
// JavaScript built-ins it relies on: String#trim, Number(string) and String#slice.

// jsSpace reports whether r is whitespace to String#trim and the \s regex class.
func jsSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xA0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000, 0xFEFF:
		return true
	}
	return r >= 0x2000 && r <= 0x200A
}

// jsTrim is String#trim.
func jsTrim(s string) string { return strings.TrimFunc(s, jsSpace) }

// jsWS is the \s class of a JavaScript regex, for Go's regexp.
const jsWS = `[\t\n\v\f\r \x{A0}\x{1680}\x{2000}-\x{200A}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}\x{FEFF}]`

// isDecimal matches a StrDecimalLiteral, /^[+-]?(Infinity|\d+\.?\d*(e[+-]?\d+)?|\.\d+(e[+-]?\d+)?)$/i
// on the e. Hand-written because it runs for every price cell of a 300 MB file.
func isDecimal(s string) bool {
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	if s[i:] == "Infinity" {
		return true
	}
	digits := func() int {
		n := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
			n++
		}
		return n
	}
	intDigits := digits()
	fracDigits := 0
	if i < len(s) && s[i] == '.' {
		i++
		fracDigits = digits()
	}
	if intDigits == 0 && fracDigits == 0 {
		return false
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		if digits() == 0 {
			return false
		}
	}
	return i == len(s)
}

var (
	hexRe = regexp.MustCompile(`^0[xX][0-9a-fA-F]+$`)
	octRe = regexp.MustCompile(`^0[oO][0-7]+$`)
	binRe = regexp.MustCompile(`^0[bB][01]+$`)
)

// jsNumber is Number(s) for a string: whitespace trimmed, "" is 0, decimal, Infinity and
// 0x/0o/0b literals; anything else is NaN.
func jsNumber(s string) float64 {
	s = jsTrim(s)
	if s == "" {
		return 0
	}
	if isDecimal(s) {
		switch strings.TrimLeft(s, "+-") {
		case "Infinity":
			if s[0] == '-' {
				return math.Inf(-1)
			}
			return math.Inf(1)
		}
		f, _ := strconv.ParseFloat(s, 64) // out of range gives ±Inf or 0, as in JS
		return f
	}
	base := 0
	switch {
	case hexRe.MatchString(s):
		base = 16
	case octRe.MatchString(s):
		base = 8
	case binRe.MatchString(s):
		base = 2
	default:
		return math.NaN()
	}
	i, ok := new(big.Int).SetString(s[2:], base)
	if !ok {
		return math.NaN()
	}
	f, _ := new(big.Float).SetInt(i).Float64()
	return f
}

// cellNumber is Number(row[i]): a missing cell is undefined, which is NaN.
func cellNumber(row []string, i int) float64 {
	if i < 0 || i >= len(row) {
		return math.NaN()
	}
	return jsNumber(row[i])
}

// cellString is String(row[i]): a missing cell reads "undefined".
func cellString(row []string, i int) string {
	if i < 0 || i >= len(row) {
		return "undefined"
	}
	return row[i]
}

// cell is row[i], with ok false when the cell is undefined.
func cell(row []string, i int) (string, bool) {
	if i < 0 || i >= len(row) {
		return "", false
	}
	return row[i], true
}

// slice16 is s.slice(0, n): the first n UTF-16 code units. A surrogate pair that would be
// split is dropped whole, since Go strings can't hold half of one.
func slice16(s string, n int) string {
	units := 0
	for i, r := range s {
		w := 1
		if r >= 0x10000 {
			w = 2
		}
		if units+w > n {
			return s[:i]
		}
		units += w
	}
	return s
}

// noNegZero turns -0 into 0. JSON.stringify writes -0 as 0; Go writes "-0".
func noNegZero(f float64) float64 {
	if f == 0 {
		return 0
	}
	return f
}

// upperSpecial are the full (one-to-many) uppercase mappings of String#toUpperCase whose
// result contains ASCII letters. Go's ToUpper uses the simple mappings, which leave these as is.
var upperSpecial = strings.NewReplacer(
	"ß", "SS", "ŉ", "ʼN", "ǰ", "J̌", "ẖ", "H̱", "ẗ", "T̈",
	"ẘ", "W̊", "ẙ", "Y̊", "ẚ", "Aʾ",
	"ﬀ", "FF", "ﬁ", "FI", "ﬂ", "FL", "ﬃ", "FFI", "ﬄ", "FFL", "ﬅ", "ST", "ﬆ", "ST",
)

// jsUpper is String#toUpperCase, close enough for names that keep only A-Z and 0-9.
func jsUpper(s string) string { return strings.ToUpper(upperSpecial.Replace(s)) }

// validUTF8 replaces invalid bytes the way decoding a Buffer as UTF-8 does (one U+FFFD each).
func validUTF8(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		r, w := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && w == 1 {
			b.WriteRune(utf8.RuneError)
		} else {
			b.WriteString(s[i : i+w])
		}
		i += w
	}
	return b.String()
}
