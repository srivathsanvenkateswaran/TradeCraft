package series

import "errors"

// Tried is one source a chart's load asked, or would have asked with a key, and how that went: what the
// chart's message says when no source could load it (the data design's "Missing data").
type Tried struct {
	Source string `json:"source"`       // the provider's display name: "Yahoo"
	ID     string `json:"id,omitempty"` // the provider's id, which Settings › Data opens at
	Why    string `json:"why"`          // in plain words: "no such symbol", "not set"
	// NoKey: the source serves the symbol's kind of market and wasn't asked, because its key isn't set.
	NoKey bool `json:"noKey,omitempty"`
	// KeyOnHost: NoKey, and the key can't be added here: the server says so to a browser on another machine,
	// where keys aren't typed (they would cross the network). The key is added on the computer TradeCraft
	// runs on.
	KeyOnHost bool `json:"keyOnHost,omitempty"`
}

// TriedOf is the sources that err, or an error it wraps, says a load tried, in the order they are asked;
// nil when it says nothing. The providers' chain says it in process and the page's client from the server's
// answer, so a caller needs neither to read it.
func TriedOf(err error) []Tried {
	var t interface{ Tried() []Tried }
	if errors.As(err, &t) {
		return t.Tried()
	}
	return nil
}
