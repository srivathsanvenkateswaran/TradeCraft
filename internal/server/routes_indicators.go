package server

import (
	"net/http"

	"tradecraft/internal/ta"
)

// GET /api/indicators: every indicator as { id, name, inputs: [{ key, type, default, options? }],
// outputs: [key] }, built-ins first, as server.js maps INDICATORS. The PTQ translator and the strategy
// builder read it.
func init() {
	register(func(s *Server) {
		s.api("GET /api/indicators", func(r *http.Request) (any, error) {
			return ta.Summaries(), nil
		})
	})
}
