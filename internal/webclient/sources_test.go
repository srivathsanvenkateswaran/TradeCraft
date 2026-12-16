package webclient

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"tradecraft/internal/alerts"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/httpx"
	"tradecraft/internal/market"
	"tradecraft/internal/providers"
	"tradecraft/internal/server"
	"tradecraft/internal/store"
)

// keyServer is a client of TradeCraft's own server with a key store in a data folder of its own (the file,
// as every test's), on the package's network, where no provider answers a key's test.
func keyServer(t *testing.T) *Client {
	t.Helper()
	useNet.Do(func() { httpx.Client.Transport, httpx.Offline = binance{}, false })
	oldDir := store.DataDir
	store.DataDir = t.TempDir()
	s := server.New(server.Config{Web: fstest.MapFS{}, Keys: server.OpenKeys()})
	alerts.Default().Stop()
	srv := httptest.NewServer(s)
	t.Cleanup(func() {
		srv.Close()
		s.State().Close()
		store.DataDir = oldDir
		for _, p := range providers.All() {
			providers.KeyChanged(p.ID())
		}
		providers.SetKeys(nil)
	})
	return &Client{Fetch: httpFetcher{srv.URL, "testpage"}}
}

func rowOf(rows []market.SourceRow, id string) market.SourceRow {
	for _, r := range rows {
		if r.ID == id {
			return r
		}
	}
	return market.SourceRow{}
}

// The page's Settings › Data talks to /api/sources and /api/pairing: a page on the host reads the rows, sets
// a key and gets it back masked, tests it, sets the SEC's contact, removes the key, and reads the pairing.
func TestSourcesOverHTTP(t *testing.T) {
	c := keyServer(t)
	var src shell.SourcesData = c.SourceKeys()
	ctx := context.Background()
	rows, host, err := src.Rows(ctx)
	if err != nil || !host {
		t.Fatalf("Rows: host %v, %v", host, err)
	}
	var ids []string
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	for _, id := range []string{"alpaca", "massive", "oanda", "finnhub", "tiingo", "fred", "coingecko", "upstox", "angelone", "fmp", "sec"} {
		if !slices.Contains(ids, id) {
			t.Errorf("the rows %v lack %s", ids, id)
		}
	}
	if st := rowOf(rows, "finnhub").State; st != "not-set" {
		t.Fatalf("Finnhub starts %q", st)
	}
	if b, err := c.SourceKeys().(shell.SourcesBackend).Backend(ctx); err != nil || b != "file" {
		t.Errorf("the backend is %q, %v", b, err)
	}

	const key = "Jw58rTbNq03ZyXcK7vLmP92HsDfG61aEuQ4oRiMt" // 40 characters that look like a key and are none
	row, err := src.Set(ctx, "finnhub", map[string]string{"key": key})
	if err != nil {
		t.Fatalf("Set: %v", err)
	}
	if row.ID != "finnhub" || row.State == "not-set" || len(row.Fields) != 1 || row.Fields[0].Masked == "" || strings.Contains(row.Fields[0].Masked, key[4:30]) {
		t.Errorf("Set answered %+v", row)
	}
	// Nothing answers the test on this network: the key is kept and isn't called refused.
	if row.State == "refused" {
		t.Errorf("a key whose test got no answer is %q", row.State)
	}
	if row, err = src.Test(ctx, "finnhub"); err != nil || row.ID != "finnhub" || row.Fields[0].Masked == "" {
		t.Errorf("Test answered %+v, %v", row, err)
	}
	if err := src.SetContact(ctx, "me@example.org"); err != nil {
		t.Fatalf("SetContact: %v", err)
	}
	rows, _, _ = src.Rows(ctx)
	if got := rowOf(rows, "sec").Fields[0].Masked; got == "" {
		t.Error("the SEC's contact isn't set")
	}
	if err := src.Remove(ctx, "finnhub"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	rows, _, _ = src.Rows(ctx)
	if r := rowOf(rows, "finnhub"); r.State != "not-set" || r.Fields[0].Masked != "" {
		t.Errorf("after Remove Finnhub is %+v", r)
	}
	// A login of a provider without a key is the server's error, in its words.
	if _, _, err := src.Login(ctx, "finnhub", ""); err == nil || !strings.Contains(err.Error(), "no daily login") {
		t.Errorf("a login of Finnhub: %v", err)
	}
	// Angel One's code goes as the day's code, and the server says what it lacks.
	if _, _, err := src.Login(ctx, "angelone", "123456"); err == nil {
		t.Error("Angel One logged in without a key")
	}

	code, until, browsers, err := src.Pairing(ctx)
	if err != nil || len(code) != 9 || until.IsZero() || len(browsers) != 0 {
		t.Errorf("Pairing: %q until %v, %v, %v", code, until, browsers, err)
	}
	if err := src.Revoke(ctx, "nobody"); err == nil {
		t.Error("revoking a browser that isn't paired is no error")
	}
}

// A page on another machine is told so, and a write it tries anyway comes back as the server's refusal.
func TestSourcesOnAPairedPage(t *testing.T) {
	var asked []string
	c := serveFunc(t, func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "GET" && r.URL.Path == "/api/sources":
			w.Write([]byte(`{"backend":"file","host":false,"rows":[{"id":"finnhub","name":"Finnhub","group":"us-stock","adds":"x","state":"works",
				"fields":[{"name":"key","label":"API key","secret":true,"masked":"Jw••••••••RiMt","from":"file","env":"TC_KEY_FINNHUB_KEY"}],"usage":{"today":3,"month":9,"limits":[]}}]}`))
		default:
			w.WriteHeader(403)
			w.Write([]byte(`{"error":"Only the computer TradeCraft runs on can enter keys"}`))
		}
	})
	src := c.SourceKeys()
	rows, host, err := src.Rows(context.Background())
	if err != nil || host || len(rows) != 1 || rows[0].Fields[0].Masked != "Jw••••••••RiMt" || rows[0].Usage.Today != 3 {
		t.Fatalf("Rows: %+v, host %v, %v", rows, host, err)
	}
	if _, err := src.Set(context.Background(), "finnhub", map[string]string{"key": "abc"}); err == nil || !strings.Contains(err.Error(), "Only the computer TradeCraft runs on") {
		t.Errorf("a write from a paired page: %v", err)
	}
	if _, _, _, err := src.Pairing(context.Background()); err == nil {
		t.Error("a paired page read the pairing")
	}
	if want := []string{"GET /api/sources", "PUT /api/sources/finnhub", "GET /api/pairing"}; !slices.Equal(asked, want) {
		t.Errorf("asked %v, want %v", asked, want)
	}
}
