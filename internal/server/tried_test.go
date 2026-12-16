package server

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
)

// triedErr is a chain's 502 with the sources it asked.
type triedErr struct {
	err   *httpx.Error
	tried []series.Tried
}

func (e triedErr) Error() string         { return e.err.Msg }
func (e triedErr) Unwrap() error         { return e.err }
func (e triedErr) Tried() []series.Tried { return e.tried }

// A failed chart's answer names the sources tried beside its text, which stays what today's browser version
// reads.
func TestAFailedChartsAnswerHasWhatWasTried(t *testing.T) {
	tried := []series.Tried{{Source: "Upstox", ID: "upstox", Why: "not set", NoKey: true}, {Source: "Yahoo", ID: "yahoo", Why: "no such symbol"}}
	err := triedErr{&httpx.Error{Msg: "No source could load this chart. Yahoo: HTTP 404", Status: 502}, tried}
	rec := httptest.NewRecorder()
	(&Server{}).writeErr(rec, httptest.NewRequest("GET", "/", nil), err)
	var got struct {
		Error string         `json:"error"`
		Tried []series.Tried `json:"tried"`
	}
	if e := json.Unmarshal(rec.Body.Bytes(), &got); e != nil || rec.Code != 502 || got.Error != err.Error() || len(got.Tried) != 2 || got.Tried[0] != tried[0] || got.Tried[1] != tried[1] {
		t.Errorf("%d %s (%v)", rec.Code, rec.Body, e)
	}
	// An error that tried nothing has no such key.
	rec = httptest.NewRecorder()
	(&Server{}).writeErr(rec, httptest.NewRequest("GET", "/", nil), &httpx.Error{Msg: "no", Status: 400})
	if b := rec.Body.String(); b != `{"error":"no"}` {
		t.Errorf("a plain error's answer is %s", b)
	}
}
