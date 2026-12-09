package server

import (
	"io"
	"net/http"

	"tradecraft/internal/notices"
)

// serveLicenses answers GET /licenses with the third-party notices, as plain text. ServeHTTP calls it
// after the host-name check and before the pairing gate: what the program is made of, and under which
// licences, is no secret, and a browser deciding whether to pair may read it.
func serveLicenses(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		sendText(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		io.WriteString(w, notices.Text())
	}
}
