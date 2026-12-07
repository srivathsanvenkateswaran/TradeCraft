package state

import (
	"bytes"
	"encoding/json"
	"errors"
)

// SameJSON reports whether a and b are the same JSON value. The order of an object's keys and
// whitespace don't count, and numbers are compared by value, as the float64 they are in the browser.
func SameJSON(a, b []byte) (bool, error) {
	if !json.Valid(a) || !json.Valid(b) {
		return false, errors.New("not valid JSON")
	}
	return sameValue(bytes.TrimSpace(a), bytes.TrimSpace(b)), nil
}

// sameValue compares two valid values without whitespace around them.
func sameValue(a, b json.RawMessage) bool {
	if x, ok := members(a); ok {
		y, ok := members(b)
		if !ok || len(x) != len(y) {
			return false
		}
		inB := make(map[string]json.RawMessage, len(y))
		for _, m := range y {
			inB[m.key] = m.value
		}
		for _, m := range x {
			if v, ok := inB[m.key]; !ok || !sameValue(m.value, v) {
				return false
			}
		}
		return true
	}
	if a[0] == '[' && b[0] == '[' {
		var x, y []json.RawMessage
		if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !sameValue(x[i], y[i]) {
				return false
			}
		}
		return true
	}
	if a[0] == '"' && b[0] == '"' {
		return unquote(a) == unquote(b)
	}
	if x, ok := readFloat(a); ok {
		y, ok := readFloat(b)
		return ok && x == y
	}
	return bytes.Equal(a, b) // true, false, null, or a number too big for a float64
}
