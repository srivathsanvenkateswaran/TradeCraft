// Package jsonx has JSON helpers that match what the browser expects from JSON.stringify.
package jsonx

import (
	"bytes"
	"encoding/json"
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
		// JS writes 1.5e-7 and 1e+21; Go pads the exponent to two digits (1.5e-07).
		b := strconv.AppendFloat(nil, v, 'e', -1, 64)
		if i := bytes.IndexByte(b, 'e'); i >= 0 && i+3 < len(b) && b[i+2] == '0' {
			b = append(b[:i+2], b[i+3:]...)
		}
		return b
	}
	return strconv.AppendFloat(nil, v, 'f', -1, 64)
}

// Marshal encodes v like json.Marshal but leaves <, > and & as they are, as JSON.stringify does.
func Marshal(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}
