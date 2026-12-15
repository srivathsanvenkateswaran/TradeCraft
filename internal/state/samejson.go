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

// sameValue compares two valid values without whitespace around them. Each is read once: a comparison
// that reads an object again for every level of it takes the square of its depth.
func sameValue(a, b json.RawMessage) bool {
	if bytes.Equal(a, b) {
		return true
	}
	x, y := readNode(a), readNode(b)
	return x != nil && y != nil && sameNode(x, y)
}
