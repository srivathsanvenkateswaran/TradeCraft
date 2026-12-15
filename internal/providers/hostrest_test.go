package providers

import (
	"context"
	"net/http"
	"testing"
	"time"
)

// A 429 or 418 from Binance's main host rests that host only: its market-data mirror serves the next chart,
// as binanceGet's hop did before the limiter.
func TestABinanceHostRestsAlone(t *testing.T) {
	for _, code := range []int{418, 429} {
		resetState()
		ok := binanceKlines(1500000000, 86400)
		setHandler(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host == "api.binance.com" {
				res := status(r, code, `{"code":-1003}`)
				res.Header.Set("Retry-After", "120")
				return res, nil
			}
			return ok(r)
		})
		for i, s := range []Symbol{sym("BINANCE", "ETHBTC"), sym("BINANCE", "BTCUSDT")} {
			ch, err := loadCandles(context.Background(), s, "1D", 10, 0)
			if err != nil || ch.Provider != "Binance" {
				t.Fatalf("HTTP %d, chart %d (%s): %q %v", code, i+1, s.ID, ch.Provider, err)
			}
		}
		r, resting := restOfSource("binance")
		if !resting || r.Host != "api.binance.com" {
			t.Fatalf("HTTP %d: rest %+v %v, want api.binance.com's alone", code, r, resting)
		}
		if _, ok := restOf("binance", "data-api.binance.vision"); ok {
			t.Fatalf("HTTP %d: the mirror rests too", code)
		}
	}
	resetState()
}

// Binance.US is a separate exchange with its own limit: 1,200 request weight a minute, apart from Binance's.
func TestBinanceUSHasItsOwnBucket(t *testing.T) {
	l := newLimiter(nil, newFakeClock())
	if src := sourceFor(context.Background(), "api.binance.us"); src != "binance-us" {
		t.Fatalf("api.binance.us is %q's", src)
	}
	if err := l.Wait(context.Background(), "binance-us", 200); err != nil {
		t.Fatal(err)
	}
	if got := l.available("binance-us"); got != 1000 {
		t.Fatalf("Binance.US has %v left, want 1000", got)
	}
	if got := l.available("binance"); got != 5000 {
		t.Fatalf("Binance's own bucket moved: %v", got)
	}
	for _, p := range ChainFor(Crypto, Bars, true) {
		if p.ID() == "binance-us" {
			t.Fatal("Binance.US is a chain of its own; it is one of the Binance link's hosts")
		}
	}
	_ = time.Second
}
