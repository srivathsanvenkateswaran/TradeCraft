package ptq

import (
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

// PTQ's replies are JSON the Node app handled with JavaScript's loose rules (truthiness,
// String(x), Number(x)); these give decoded JSON values the same treatment.

// truthy is Boolean(v) for a decoded JSON value (or undefined).
func truthy(v any) bool {
	switch x := v.(type) {
	case nil, undefinedT:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && !math.IsNaN(x)
	case string:
		return x != ""
	}
	return true // arrays and objects
}

// toString is String(v) for a decoded JSON value (or undefined).
func toString(v any) string {
	switch x := v.(type) {
	case undefinedT:
		return "undefined"
	case nil:
		return "null"
	case bool:
		return strconv.FormatBool(x)
	case float64:
		return numberString(x)
	case string:
		return x
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			if e != nil {
				parts[i] = toString(e)
			}
		}
		return strings.Join(parts, ",")
	}
	return "[object Object]"
}

// numberString is Number#toString for a finite number.
func numberString(f float64) string {
	abs := math.Abs(f)
	if abs != 0 && (abs < 1e-6 || abs >= 1e21) {
		s := strconv.FormatFloat(f, 'e', -1, 64) // 1e-07 -> 1e-7, as JavaScript writes it
		mant, exp, _ := strings.Cut(s, "e")
		sign := exp[:1]
		exp = strings.TrimLeft(exp[1:], "0")
		return mant + "e" + sign + exp
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

var (
	decimalRe = regexp.MustCompile(`^[+-]?(?:Infinity|\d+\.?\d*(?:[eE][+-]?\d+)?|\.\d+(?:[eE][+-]?\d+)?)$`)
	radixRe   = regexp.MustCompile(`^0(?:[xX][0-9a-fA-F]+|[oO][0-7]+|[bB][01]+)$`)
)

// toNumber is Number(v) for a decoded JSON value.
func toNumber(v any) float64 {
	switch x := v.(type) {
	case nil:
		return 0
	case bool:
		if x {
			return 1
		}
		return 0
	case float64:
		return x
	case string:
		s := strings.TrimFunc(x, jsSpace)
		switch {
		case s == "":
			return 0
		case decimalRe.MatchString(s):
			if strings.HasSuffix(s, "Infinity") {
				if s[0] == '-' {
					return math.Inf(-1)
				}
				return math.Inf(1)
			}
			f, _ := strconv.ParseFloat(s, 64)
			return f
		case radixRe.MatchString(s):
			base := map[byte]int{'x': 16, 'o': 8, 'b': 2}[s[1]|0x20]
			n, _ := new(big.Int).SetString(s[2:], base)
			f, _ := new(big.Float).SetInt(n).Float64()
			return f
		}
		return math.NaN()
	case []any:
		return toNumber(toString(x))
	}
	return math.NaN()
}

// jsSpace is whitespace to String#trim.
func jsSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xA0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000, 0xFEFF:
		return true
	}
	return r >= 0x2000 && r <= 0x200A
}

// EncodeURIComponent escapes s as JavaScript's encodeURIComponent does: everything but
// A-Z a-z 0-9 - _ . ! ~ * ' ( ) is percent-encoded as UTF-8.
func EncodeURIComponent(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.IndexByte("-_.!~*'()", c) >= 0 {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hex[c>>4])
		b.WriteByte(hex[c&15])
	}
	return b.String()
}
