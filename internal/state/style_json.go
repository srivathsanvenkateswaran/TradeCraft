package state

import (
	"encoding/json"
	"errors"
)

// MarshalJSON writes a drawing's style as state.json has it, its unknown keys with it: for a copy kept
// elsewhere, as the window's preferences keep a tool's last style.
func (s Style) MarshalJSON() ([]byte, error) {
	w := &writer{}
	w.record(&s)
	if w.err != nil {
		return nil, w.err
	}
	return w.b, nil
}

// UnmarshalJSON reads a style as state.json has it; a key it doesn't know, or one whose value doesn't fit,
// is kept as it was.
func (s *Style) UnmarshalJSON(b []byte) error {
	x, ok := recordCodec[Style]().read(json.RawMessage(b))
	if !ok {
		return errors.New("a style is a JSON object")
	}
	*s = x
	return nil
}
