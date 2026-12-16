package server_test

import (
	"strings"
	"testing"
)

// "after" bodies of a numbered PATCH carry paper past the paper rule.
func TestAfterBodiesDontCarryPaper(t *testing.T) {
	srv, _ := newTestServer(t)
	page := []string{"x-tc-client", "pageone"}
	ask(t, srv, "PATCH", "/api/state?n=1", `{"watchlists":{"a":[]}}`, 200, page...)
	got := ask(t, srv, "PATCH", "/api/state?n=2", `{"watchlists":{"b":[]},"after":{"1":{"watchlists":{"b":[]},"paper":{"initial":1,"cash":999999999,"feePct":0,"positions":{},"orders":[],"history":[]}}}}`, 200, page...)
	st := ask(t, srv, "GET", "/api/state?keys=paper", "", 200)
	t.Logf("answer %s; state paper %s", got, st)
	if strings.Contains(string(st), "999999999") {
		t.Errorf("BYPASS: paper written through after")
	}
	acct := ask(t, srv, "GET", "/api/paper", "", 200)
	t.Logf("engine account: %s", acct)
}

// a request body's bracket flag skips the buying power check.
func TestAnOrderRequestCantSetWhatTheAccountSets(t *testing.T) {
	_, do := testServer(t)
	st, b := do("POST", "/api/paper/orders", `{"symbol":"US:AAPL","side":"buy","type":"limit","price":100,"qty":1e9,"bracket":true}`)
	t.Logf("%d %.300s", st, b)
	if st == 200 {
		t.Errorf("BYPASS: 1e9 at 100 accepted past buying power")
	}
}
