package providers

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestCoinGeckoDemoKeyHeader(t *testing.T) {
	withKeys(t, testKeys{"coingecko/key": madeUpKey})
	serve(t, map[string]string{"/api/v3/coins/markets": "coingecko/markets.json"})
	rows, err := coingeckoMarkets(context.Background(), 1)
	if err != nil || len(rows) != 2 {
		t.Fatalf("%d rows, %v", len(rows), err)
	}
	if r := rows[0]; r.Symbol != "BTC" || r.Name != "Bitcoin" || r.Price != 101234.5 || r.MarketCap != 2.01e12 || r.ChangePct != -1.25 {
		t.Errorf("%+v", r)
	}
	if c := callList()[0]; c.headers.Get("X-Cg-Demo-Api-Key") != madeUpKey {
		t.Errorf("asked %s with %v", c.url, c.headers)
	}
	noKeyAnywhere(t, madeUpKey, "")
	d := Declared(Lookup("coingecko"))
	if d.Limits[0].N < 50 || len(d.Limits) != 2 || d.Limits[1].N != 10000 || !d.Limits[1].Budget {
		t.Errorf("with a key the limits are %+v", d.Limits)
	}
}

func TestCoinGeckoKeylessStillWorks(t *testing.T) {
	withKeys(t, testKeys{})
	serve(t, map[string]string{"/api/v3/coins/markets": "coingecko/markets.json"})
	if rows, err := coingeckoMarkets(context.Background(), 1); err != nil || len(rows) != 2 {
		t.Fatalf("%d rows, %v", len(rows), err)
	}
	if c := callList()[0]; c.headers.Get("X-Cg-Demo-Api-Key") != "" {
		t.Errorf("a key was sent: %v", c.headers)
	}
	if !keyed(Lookup("coingecko")) || KeyStateOf(Lookup("coingecko")).State != StateNotSet {
		t.Errorf("without a key it isn't asked, or its key counts as set")
	}
	if d := Declared(Lookup("coingecko")); len(d.Limits) != 1 || d.Limits[0] != (Limit{Per: time.Minute, N: 10}) {
		t.Errorf("the limits are %+v", d.Limits)
	}
}

// A key CoinGecko refuses doesn't take the keyless data away.
func TestARefusedCoinGeckoKeyIsLeftOut(t *testing.T) {
	withKeys(t, testKeys{"coingecko/key": madeUpKey})
	KeyChanged("coingecko")
	setHandler(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("X-Cg-Demo-Api-Key") != "" {
			return status(r, 401, `{"status":{"error_code":10002}}`), nil
		}
		return status(r, 200, "[]"), nil
	})
	coingeckoMarkets(context.Background(), 1)
	if _, err := coingeckoMarkets(context.Background(), 1); err != nil {
		t.Errorf("after the refusal: %v", err)
	}
	if st := KeyStateOf(Lookup("coingecko")); st.State != StateRefused {
		t.Errorf("the row says %+v", st)
	}
}
