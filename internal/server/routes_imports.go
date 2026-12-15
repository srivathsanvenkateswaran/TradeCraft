package server

import (
	"net/http"

	"tradecraft/internal/imports"
)

// Your own data files (internal/imports): bars chart as CSV:<NAME>. Signal files become
// custom indicators, so POST /api/import/signal lives in routes_signal.go.
func init() {
	register(func(s *Server) {
		// Like the Node app, the list answers any method.
		s.api("/api/imports", func(r *http.Request) (any, error) {
			return imports.ListImports(), nil
		})
		s.api("POST /api/import/bars", func(r *http.Request) (any, error) {
			done, err := oneImport()
			if err != nil {
				return nil, err
			}
			defer done()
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

// importing has room for the one import that runs. A file can be 300 MB, and takes several times that in
// memory while it is read.
var importing = make(chan struct{}, 1)

// oneImport begins an import, or answers 429 while another runs. done is to be called at its end.
func oneImport() (done func(), err error) {
	select {
	case importing <- struct{}{}:
		return func() { <-importing }, nil
	default:
		return nil, Errorf(429, "Another file is being imported. Try again once it is done")
	}
}
