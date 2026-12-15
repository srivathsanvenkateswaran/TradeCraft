package server

import (
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"tradecraft/internal/httpx"
)

// A source that takes its key in the URL (FRED, FMP) never has the key reach a 502 text.
func TestA502TextIsRedacted(t *testing.T) {
	const secret = "TOPSECRET42"
	for _, err := range []error{
		&httpx.Error{Msg: "https://api.stlouisfed.org/fred/series?series_id=GDP&api_key=" + secret + " returned HTTP 500", Status: 500, Upstream: true},
		fmt.Errorf("asking %s: %w", "https://x.example/a?apikey="+secret, errors.New("timed out")),
	} {
		rec := httptest.NewRecorder()
		(&Server{}).writeErr(rec, httptest.NewRequest("GET", "/", nil), err)
		if b := rec.Body.String(); strings.Contains(b, secret) || !strings.Contains(b, "REDACTED") {
			t.Errorf("%d %s", rec.Code, b)
		}
	}
}
