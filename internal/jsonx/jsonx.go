// Package jsonx has JSON helpers that match what the browser expects from JSON.stringify.
package jsonx

import (
	"math"
	"strconv"
)

// F is a float64 that encodes NaN and ±Inf as null, as JSON.stringify does. Use it for any
// computed number that can be undefined (indicator warm-up, empty stats).
type F float64

// MarshalJSON implements json.Marshaler.
func (f F) MarshalJSON() ([]byte, error) {
	return Num(float64(f)), nil
}

// Num formats v the way JavaScript's Number#toString does for JSON output.
func Num(v float64) []byte {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return []byte("null")
	}
	abs := math.Abs(v)
	if abs != 0 && (abs < 1e-6 || abs >= 1e21) {
		return strconv.AppendFloat(nil, v, 'e', -1, 64)
	}
	return strconv.AppendFloat(nil, v, 'f', -1, 64)
}
