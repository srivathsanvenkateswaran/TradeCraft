package server

import (
	"encoding/json"
	"net/http"

	"tradecraft/internal/store"
)

// Saved layout, watchlists and drawings: one JSON object, patched key by key.
func init() {
	register(func(s *Server) {
		s.api("GET /api/state", func(r *http.Request) (any, error) {
			raw := store.ReadRaw("state")
			if raw == nil {
				raw = json.RawMessage("{}")
			}
			return raw, nil
		})
		s.api("PUT /api/state", func(r *http.Request) (any, error) {
			var patch map[string]json.RawMessage
			if err := ReadBody(r, 20e6, &patch); err != nil {
				return nil, err
			}
			next := map[string]json.RawMessage{}
			store.Read("state", &next)
			for k, v := range patch {
				next[k] = v
			}
			if err := store.Write("state", next); err != nil {
				return nil, err
			}
			return map[string]bool{"ok": true}, nil
		})
	})
}
