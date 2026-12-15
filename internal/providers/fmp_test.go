package providers

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func withFMP(t *testing.T) {
	t.Helper()
	withKeys(t, testKeys{"fmp/apiKey": madeUpKey})
	old := ActiveLimiter()
	SetLimiter(NewLimiter(nil))
	t.Cleanup(func() { SetLimiter(old) })
	serve(t, map[string]string{
		"/stable/income-statement":        "fmp/income.json",
		"/stable/balance-sheet-statement": "fmp/balance.json",
		"/stable/cash-flow-statement":     "fmp/cash.json",
	})
}

func TestFMPKeyIsRedacted(t *testing.T) {
	withFMP(t)
	fmpStatements(context.Background(), "AAPL", "annual")
	u := callList()[0].url
	if !strings.Contains(u, "apikey="+madeUpKey) {
		t.Fatalf("asked %s", u)
	}
	if r := Redact(u); strings.Contains(r, madeUpKey) || !strings.Contains(r, "apikey=REDACTED") || !strings.Contains(r, "symbol=AAPL") {
		t.Errorf("redacted: %s", r)
	}
	for _, code := range []int{200, 401, 402, 429, 500} {
		KeyChanged("fmp")
		setHandler(func(r *http.Request) (*http.Response, error) { return status(r, code, r.URL.String()), nil })
		var err, err2 error
		out := logs(func() {
			_, err = fmpStatements(context.Background(), "AAPL", "annual")
			err2 = ProbeKey(context.Background(), "fmp")
		})
		if err == nil {
			t.Errorf("HTTP %d: no error", code)
		}
		noKeyAnywhere(t, madeUpKey, out, err, err2)
	}
}

func TestFMPStatements(t *testing.T) {
	withFMP(t)
	st, err := fmpStatements(context.Background(), "AAPL", "annual")
	if err != nil || len(st) != 3 {
		t.Fatalf("%+v, %v", st, err)
	}
	inc := st[0]
	if inc.Name != "Income statement" || inc.Period != "FY" || len(inc.Columns) != 2 || inc.Columns[0] != "FY2025" || inc.Rows[0].Metric.Name != "Revenue" ||
		*inc.Rows[0].Values[0] != 416161000000 || *inc.Rows[0].Values[1] != 391035000000 {
		t.Errorf("%+v", inc)
	}
	if st[2].Name != "Cash flow" || *st[2].Rows[0].Values[0] != 111482000000 {
		t.Errorf("%+v", st[2])
	}
	// Three requests of 250 a day, kept a day.
	fmpStatements(context.Background(), "AAPL", "annual")
	if n := len(callList()); n != 3 {
		t.Errorf("%d requests", n)
	}
	if got := ids(ChainFor(USStock, Fundamentals, true)); len(got) != 1 || got[0] != "fmp" {
		t.Errorf("the chain is %v", got)
	}
}

func TestFMPBudgetPerDay(t *testing.T) {
	withFMP(t)
	u := memUsage()
	u.addAt("fmp", 250, 0, time.Now())
	SetLimiter(NewLimiter(u))
	if _, err := fmpStatements(context.Background(), "AAPL", "annual"); err == nil || !strings.Contains(err.Error(), "250 requests a day") {
		t.Errorf("the 251st: %v", err)
	}
	if len(callList()) != 0 {
		t.Error("it was asked")
	}
	var bytes bool
	for _, l := range Declared(Lookup("fmp")).Limits {
		bytes = bytes || l.Bytes && l.Budget && l.N == 500_000_000
	}
	if !bytes {
		t.Error("no monthly budget in bytes")
	}
}
