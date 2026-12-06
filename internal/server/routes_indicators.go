package server

import (
	"net/http"

	"tradecraft/internal/ta"
)

// GET /api/indicators: every indicator as { id, name, inputs: [{ key, type, default, options? }],
// outputs: [key] }, as server.js maps INDICATORS: the built-ins first, then the custom indicators in the
// order they were loaded (routes_custom.go registers them). The PTQ translator and the strategy builder
// read it.
func init() {
	register(func(s *Server) {
		s.api("GET /api/indicators", func(r *http.Request) (any, error) {
			return ta.Summaries(), nil
		})
	})
}
