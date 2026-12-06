package server

import (
	"net/http"

	"tradecraft/internal/imports"
)

// Your own data files (internal/imports): bars chart as CSV:<NAME>. POST /api/import/signal
// waits for the custom indicator loader and still goes to the legacy server.
func init() {
	register(func(s *Server) {
		// Like the Node app, the list answers any method.
		s.api("/api/imports", func(r *http.Request) (any, error) {
			return imports.ListImports(), nil
		})
		s.api("POST /api/import/bars", func(r *http.Request) (any, error) {
			text, err := ReadText(r, 300e6)
			if err != nil {
				return nil, err
			}
			// Object.fromEntries(url.searchParams): the last ?name= wins.
			name := ""
			if v := r.URL.Query()["name"]; len(v) > 0 {
				name = v[len(v)-1]
			}
			return imports.ImportBars(name, text)
		})
	})
}
