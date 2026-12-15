package providers

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"tradecraft/internal/version"
)

const madeUpContact = "someone.made-up@contact.example"

func withSec(t *testing.T) {
	t.Helper()
	withKeys(t, testKeys{"sec/contact": madeUpContact})
	serve(t, map[string]string{
		"/files/company_tickers.json":               "sec/tickers.json",
		"/api/xbrl/companyfacts/CIK0000320193.json": "sec/facts.json",
	})
}

func TestSecUserAgentCarriesTheContact(t *testing.T) {
	withSec(t)
	if _, err := secFacts(context.Background(), "AAPL"); err != nil {
		t.Fatal(err)
	}
	for _, c := range callList() {
		if got := c.headers.Get("User-Agent"); got != version.UserAgent()+" "+madeUpContact {
			t.Errorf("%s: User-Agent %q", c.url, got)
		}
		if !strings.HasSuffix(c.host, "sec.gov") {
			t.Errorf("asked %s", c.url)
		}
	}
}

func TestSecIsNotAskedWithoutAContact(t *testing.T) {
	withSec(t)
	SetKeys(testKeys{})
	if _, err := secFacts(context.Background(), "AAPL"); err == nil {
		t.Error("no error")
	}
	if _, err := secTickers(context.Background()); err == nil || len(callList()) != 0 {
		t.Errorf("%v, %d requests", err, len(callList()))
	}
	if got := ids(ChainFor(USStock, Fundamentals, true)); len(got) != 1 || got[0] != "nasdaq" { // keyless, last
		t.Errorf("the chain is %v", got)
	}
}

func TestSecFactsRevenue(t *testing.T) {
	withSec(t)
	f, err := secFacts(context.Background(), "aapl")
	if err != nil || f.Name != "Apple Inc." {
		t.Fatalf("%+v, %v", f, err)
	}
	rev := f.Line("revenue")
	if len(rev) != 3 {
		t.Fatalf("%+v", rev)
	}
	// Both tags, by period; of one period's figures, the one filed last.
	if rev[0].Value != 265809000000 || rev[0].End != "2018-09-29" {
		t.Errorf("2018: %+v", rev[0])
	}
	if rev[1].Start != "2024-09-29" || rev[1].Value != 416161000000 || rev[2].Start != "2025-06-29" {
		t.Errorf("2025: %+v", rev[1:])
	}
	if eps := f.Line("epsDiluted"); len(eps) != 1 || eps[0].Value != 7.46 || eps[0].Unit != "USD/shares" {
		t.Errorf("EPS: %+v", eps)
	}
	if _, err := secFacts(context.Background(), "NOSUCH"); err == nil {
		t.Error("a ticker SEC doesn't list")
	}
	// Kept a day: asked again, nothing is fetched.
	n := len(callList())
	if _, err := secFacts(context.Background(), "AAPL"); err != nil || len(callList()) != n {
		t.Errorf("fetched again: %d, then %d", n, len(callList()))
	}
}

func TestTheContactIsNeverLogged(t *testing.T) {
	withSec(t)
	for _, h := range []func(r *http.Request) (*http.Response, error){
		drop, func(r *http.Request) (*http.Response, error) { return status(r, 403, r.UserAgent()), nil },
		func(r *http.Request) (*http.Response, error) { return status(r, 200, r.UserAgent()), nil },
	} {
		KeyChanged("sec")
		setHandler(h)
		var err, err2 error
		out := logs(func() {
			_, err = secFacts(context.Background(), "AAPL")
			err2 = ProbeKey(context.Background(), "sec")
		})
		if err == nil {
			t.Error("no error")
		}
		noKeyAnywhere(t, madeUpContact, out, err, err2)
	}
}
