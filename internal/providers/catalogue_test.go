package providers

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func symbolsOf(rs []SearchResult) []string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = r.Symbol
	}
	return out
}

func TestCataloguesMergeIntoSearch(t *testing.T) {
	ks := withUpstox(t, true)
	base := handler
	setHandler(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/v1/finance/search" {
			return status(r, 200, `{"quotes":[{"symbol":"RELIANCE.NS","shortname":"RELIANCE INDUSTRIES","quoteType":"EQUITY","exchDisp":"NSE"}]}`), nil
		}
		return base(r)
	})
	got := Search(context.Background(), "RELIANCE")
	syms := symbolsOf(got)
	yahoo, nse := slices.Index(syms, "YAHOO:RELIANCE.NS"), slices.Index(syms, "NSE:RELIANCE")
	if yahoo < 0 || nse < yahoo {
		t.Fatalf("today's first, the catalogue's after them: %v", syms)
	}
	if got[nse] != (SearchResult{"NSE:RELIANCE", "RELIANCE INDUSTRIES LTD", "stock", "NSE"}) {
		t.Errorf("%+v", got[nse])
	}
	// The ticker's own match before the names', stocks and indices only.
	if i, j := slices.Index(syms, "BSE:RELIANCE"), slices.Index(syms, "NSE:RPOWER"); i < 0 || j < i {
		t.Errorf("%v", syms)
	}
	for _, s := range syms {
		if strings.Contains(s, "BOND") || strings.Contains(s, "FUT") {
			t.Errorf("%s is listed", s)
		}
	}
	// Without the key as today: the instrument file isn't even asked for.
	clear(ks)
	KeyChanged("upstox")
	resetCalls()
	if syms := symbolsOf(Search(context.Background(), "RELIANCE")); slices.Contains(syms, "NSE:RELIANCE") {
		t.Errorf("%v", syms)
	}
	for _, c := range callList() {
		if strings.Contains(c.host, "upstox") {
			t.Errorf("asked %s", c.url)
		}
	}
}

func instrumentRequests() int {
	n := 0
	for _, c := range callList() {
		if strings.Contains(c.url, "/instruments/") {
			n++
		}
	}
	return n
}

func TestACatalogueIsRefreshedDaily(t *testing.T) {
	withUpstox(t, true)
	dir := t.TempDir()
	SetRefCache(dir, true)
	defer SetRefCache("", false)
	c := catalogues["upstox"]
	now := time.Now()
	c.now = func() time.Time { return now }
	defer func() { c.now = time.Now }()
	ctx := context.Background()
	for range 3 {
		if c.find(ctx, "NSE:RELIANCE") == nil {
			t.Fatal("not found")
		}
	}
	if n := instrumentRequests(); n != 2 { // NSE's and BSE's
		t.Errorf("%d requests, want 2", n)
	}
	// Another start reads the file.
	c.forgetMemory()
	if c.find(ctx, "NSE:RELIANCE") == nil || instrumentRequests() != 2 {
		t.Errorf("after a restart %d requests", instrumentRequests())
	}
	now = now.Add(25 * time.Hour)
	c.find(ctx, "NSE:RELIANCE")
	if instrumentRequests() != 4 {
		t.Errorf("a day later %d requests, want 4", instrumentRequests())
	}
	// A refresh that fails keeps yesterday's list.
	now = now.Add(25 * time.Hour)
	setHandler(failEverything)
	if c.find(ctx, "NSE:RELIANCE") == nil {
		t.Error("the old list is gone")
	}
	// The file has nothing of the key, and goes with it.
	b, err := os.ReadFile(filepath.Join(dir, "upstox.json"))
	if err != nil || strings.Contains(string(b), madeUpToken) || strings.Contains(string(b), madeUpKey) {
		t.Errorf("the file: %v", err)
	}
	if err := Forget("upstox"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "upstox.json")); !os.IsNotExist(err) {
		t.Errorf("the file after Forget: %v", err)
	}
}

// A process without the data folder's lock reads the files and writes none.
func TestAReadOnlyProcessWritesNoCatalogue(t *testing.T) {
	withUpstox(t, true)
	dir := t.TempDir()
	SetRefCache(dir, false)
	defer SetRefCache("", false)
	if catalogues["upstox"].find(context.Background(), "NSE:RELIANCE") == nil {
		t.Fatal("not found")
	}
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Errorf("wrote %v", files)
	}
}

func TestOandasAndAlpacasCatalogues(t *testing.T) {
	withUpstox(t, false)
	SetKeys(testKeys{"oanda/token": madeUpKey, "alpaca/keyId": madeUpKey, "alpaca/secretKey": madeUpKey})
	serve(t, map[string]string{
		"/v3/accounts": "oanda/accounts.json",
		"/v3/accounts/101-001-0000001-001/instruments": "oanda/instruments.json",
		"/v2/assets": "alpaca/assets.json",
	})
	if len(Catalogues()) != 2 {
		t.Errorf("%d catalogues", len(Catalogues()))
	}
	if syms := symbolsOf(Search(context.Background(), "NAS 100")); !slices.Contains(syms, "OANDA:NAS100_USD") {
		t.Errorf("%v", syms)
	}
	if syms := symbolsOf(Search(context.Background(), "apple inc")); !slices.Contains(syms, "US:AAPL") {
		t.Errorf("%v", syms)
	}
}
