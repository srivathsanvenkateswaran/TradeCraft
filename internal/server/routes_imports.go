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
			text, done, err := upload(r, 300e6)
			if err != nil {
				return nil, err
			}
			defer done()
			// Object.fromEntries(url.searchParams): the last ?name= wins.
			name := ""
			if v := r.URL.Query()["name"]; len(v) > 0 {
				name = v[len(v)-1]
			}
			return imports.ImportBars(name, text)
		})
	})
}

// uploading has room for one file on its way from the host and one from the paired browsers together, so a
// slow one of theirs doesn't keep the host waiting. importing has room for the one file that is being read:
// it can be 300 MB, and takes several times that in memory.
var (
	uploading = struct{ host, paired chan struct{} }{make(chan struct{}, 1), make(chan struct{}, 1)}
	importing = make(chan struct{}, 1)
)

// upload is the file in r's body, once it is there and no other is being imported. It is a 429 while the
// same side uploads another. done is to be called at the import's end.
func upload(r *http.Request, limit int64) (text string, done func(), err error) {
	slot := uploading.paired
	if fromHost(r) {
		slot = uploading.host
	}
	select {
	case slot <- struct{}{}:
	default:
		return "", nil, Errorf(429, "Another file is being imported. Try again once it is done")
	}
	text, err = ReadText(r, limit)
	if err != nil {
		<-slot
		return "", nil, err
	}
	select {
	case importing <- struct{}{}:
		return text, func() { <-importing; <-slot }, nil
	case <-r.Context().Done():
		<-slot
		return "", nil, r.Context().Err()
	}
}
